import * as monaco from 'monaco-editor';
import { DockviewApi } from 'dockview-core';
import './tabbed-editor.css';

export interface FileTab {
  path: string;
  fsId: string;
  fsName?: string;
  content: string;
  modified: boolean;
  isRecipe?: boolean;
  isRunning?: boolean;
  currentLine?: number;
  editor?: monaco.editor.IStandaloneCodeEditor;
  model?: monaco.editor.ITextModel;
  viewState?: monaco.editor.ICodeEditorViewState;
  decorations?: string[];
  executionDecorations?: string[];
  validateTimer?: ReturnType<typeof setTimeout>;
}

/** One error in a file, from the validator. line and column count from 1. */
export interface EditorDiagnostic {
  line: number;
  column: number;
  message: string;
}

/** Returns the errors in content, as if it were saved at path. */
export type EditorValidator = (path: string, fsId: string, content: string) => Promise<EditorDiagnostic[]>;

const VALIDATE_DELAY_MS = 400;

export class TabbedEditor {
  private container: HTMLElement;
  private dockview: DockviewApi | null = null;
  private tabs: Map<string, FileTab> = new Map(); // Key is now fsId:path
  private activeTab: string | null = null;
  private onChange?: (path: string, content: string, modified: boolean, fsId?: string) => void;
  private onTabSwitch?: (path: string, fsId: string) => void;
  private validator?: EditorValidator;
  private tabBar: HTMLElement | null = null;
  private editorContainer: HTMLElement | null = null;
  
  private static isDarkMode(): boolean {
    return document.documentElement.classList.contains('dark');
  }

  private static getThemeForLanguage(language: string): string {
    const dark = TabbedEditor.isDarkMode();
    if (language === 'sdl') return dark ? 'sdl-dark' : 'sdl-light';
    if (language === 'recipe') return dark ? 'recipe-dark' : 'recipe-light';
    return dark ? 'vs-dark' : 'vs';
  }

  constructor(container: HTMLElement, dockview: DockviewApi) {
    this.container = container;
    this.dockview = dockview;
    this.initializeMonaco();
    this.initializeLayout();
    this.watchThemeChanges();
  }

  /** Switch Monaco global theme when dark/light mode toggles */
  private watchThemeChanges(): void {
    const observer = new MutationObserver(() => {
      // Monaco theme is global — use the active tab's language to pick the right variant
      const activeTabKey = this.activeTab;
      const activeTab = activeTabKey ? this.tabs.get(activeTabKey) : null;
      const lang = activeTab?.model?.getLanguageId() || 'plaintext';
      const theme = TabbedEditor.getThemeForLanguage(lang);
      monaco.editor.setTheme(theme);
    });
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });
  }

  private initializeMonaco() {
    // Register SDL language
    monaco.languages.register({ id: 'sdl' });

    // Define SDL syntax highlighting
    monaco.languages.setMonarchTokensProvider('sdl', {
      keywords: [
        'component', 'interface', 'system', 'method', 'use', 'import', 'let', 'return',
        'if', 'else', 'switch', 'case', 'default', 'for', 'go', 'wait',
        'sample', 'distribute', 'enum', 'type', 'latency', 'capacity',
        'errorRate', 'self', 'config', 'true', 'false'
      ],
      
      operators: ['=', '.', ',', ':', ';', '(', ')', '{', '}', '[', ']'],
      
      symbols: /[=><!~?:&|+\-*\/\^%]+/,
      
      tokenizer: {
        root: [
          // Comments
          [/\/\/.*$/, 'comment'],
          [/\/\*/, 'comment', '@comment'],
          
          // Keywords
          [/\b(component|system|method|use|import|let|return|if|else|switch|case|default|for|go|wait|sample|distribute|enum|type)\b/, 'keyword'],
          
          // Properties
          [/\b(latency|capacity|errorRate|config)\b/, 'type'],
          
          // Identifiers
          [/[a-zA-Z_]\w*/, {
            cases: {
              '@keywords': 'keyword',
              '@default': 'identifier'
            }
          }],
          
          // Numbers
          [/\d+(\.\d+)?(ms|s|m|h)?/, 'number'],
          [/\d+%/, 'number'],
          
          // Strings
          [/"([^"\\]|\\.)*$/, 'string.invalid'],
          [/"/, 'string', '@string'],
          
          // Delimiters
          [/[{}()\[\]]/, 'delimiter'],
          [/[<>](?!@symbols)/, 'delimiter'],
          
          // Operators
          [/@symbols/, {
            cases: {
              '@operators': 'operator',
              '@default': ''
            }
          }],
        ],
        
        comment: [
          [/[^\/*]+/, 'comment'],
          [/\*\//, 'comment', '@pop'],
          [/[\/*]/, 'comment']
        ],
        
        string: [
          [/[^\\"]+/, 'string'],
          [/\\./, 'string.escape'],
          [/"/, 'string', '@pop']
        ]
      }
    });

    // Define SDL themes — inherit all colors from Monaco's built-in vs/vs-dark,
    // only add token rules for SDL-specific syntax highlighting
    const sdlTokenRules = [
      { token: 'comment', foreground: '6A9955' },
      { token: 'keyword', foreground: '569CD6' },
      { token: 'type', foreground: '4EC9B0' },
      { token: 'string', foreground: 'CE9178' },
      { token: 'number', foreground: 'B5CEA8' },
      { token: 'operator', foreground: 'D4D4D4' }
    ];
    monaco.editor.defineTheme('sdl-dark', {
      base: 'vs-dark', inherit: true, rules: sdlTokenRules, colors: {}
    });
    monaco.editor.defineTheme('sdl-light', {
      base: 'vs', inherit: true, rules: sdlTokenRules, colors: {}
    });

    // Register Recipe language
    monaco.languages.register({ id: 'recipe' });

    // Define Recipe syntax highlighting
    monaco.languages.setMonarchTokensProvider('recipe', {
      keywords: ['sdl', 'echo', 'read'],
      
      tokenizer: {
        root: [
          // Comments
          [/^#.*$/, 'comment'],
          
          // SDL commands
          [/^sdl\s+(load|use|gen|metrics|set|canvas)/, 'keyword'],
          
          // Echo statements
          [/^echo\s+/, 'keyword'],
          
          // Read (pause) statements
          [/^read\s*$/, 'keyword'],
          
          // Strings in quotes
          [/"([^"\\]|\\.)*"/, 'string'],
          [/'([^'\\]|\\.)*'/, 'string'],
          
          // Numbers
          [/\d+(\.\d+)?/, 'number'],
          
          // Variables (shown as errors)
          [/\$\w+/, 'invalid'],
          [/\$\{[^}]+\}/, 'invalid'],
          
          // Unsupported shell constructs
          [/^\s*(if|for|while|case|function)\s+/, 'invalid'],
          [/\|/, 'invalid'],
          [/>>?/, 'invalid'],
          [/</, 'invalid'],
          [/&\s*$/, 'invalid'],
          
          // Component.method patterns
          [/\b\w+\.\w+\b/, 'type'],
          
          // Flags
          [/--\w+/, 'attribute'],
          
          // Default
          [/.*/, 'text']
        ]
      }
    });

    // Define Recipe themes — same pattern, inherit from built-in
    const recipeTokenRules: monaco.editor.ITokenThemeRule[] = [
      { token: 'comment', foreground: '6A9955' },
      { token: 'keyword', foreground: '569CD6' },
      { token: 'string', foreground: 'CE9178' },
      { token: 'number', foreground: 'B5CEA8' },
      { token: 'type', foreground: '4EC9B0' },
      { token: 'attribute', foreground: '9CDCFE' },
      { token: 'invalid', foreground: 'FF6B6B', fontStyle: 'bold' },
      { token: 'text', foreground: 'D4D4D4' }
    ];
    monaco.editor.defineTheme('recipe-dark', {
      base: 'vs-dark', inherit: true, rules: recipeTokenRules, colors: {}
    });
    monaco.editor.defineTheme('recipe-light', {
      base: 'vs', inherit: true, rules: recipeTokenRules, colors: {}
    });
  }

  private initializeLayout() {
    // Create layout structure
    this.container.innerHTML = `
      <div class="editor-layout flex flex-col h-full">
        <div class="tab-bar flex items-center bg-gray-800 border-b border-gray-700 overflow-x-auto" style="height: 35px; flex-shrink: 0;"></div>
        <div class="editor-content flex-1 overflow-hidden"></div>
      </div>
    `;
    
    this.tabBar = this.container.querySelector('.tab-bar');
    this.editorContainer = this.container.querySelector('.editor-content');
    
    this.showWelcome();
  }
  
  private showWelcome() {
    if (!this.editorContainer) return;
    
    // Show welcome message in the editor container
    this.editorContainer.innerHTML = `
      <div class="flex items-center justify-center h-full text-gray-400">
        <div class="text-center">
          <div class="text-lg mb-2">SDL Editor</div>
          <div class="text-sm">Open a file from the file explorer to get started</div>
        </div>
      </div>
    `;
  }

  setChangeHandler(handler: (path: string, content: string, modified: boolean, fsId?: string) => void) {
    this.onChange = handler;
  }

  setTabSwitchHandler(handler: (path: string, fsId: string) => void) {
    this.onTabSwitch = handler;
  }

  /** Sets the validator that marks errors in .sdl tabs as they're edited (#110). */
  setValidator(validator: EditorValidator) {
    this.validator = validator;
  }


  async openFile(path: string, content: string, readOnly: boolean = false, fsId: string = 'local', fsName?: string) {
    const tabKey = `${fsId}:${path}`;
    
    // Check if file is already open
    if (this.tabs.has(tabKey)) {
      this.switchToTab(tabKey);
      return;
    }

    // Create a new tab
    this.createTabElement(tabKey, path, fsId, fsName);
    
    // Create editor container
    const editorContainer = document.createElement('div');
    editorContainer.className = 'h-full';
    editorContainer.style.display = 'none'; // Initially hidden
    
    // Determine language based on file extension, theme based on current mode
    let language = 'plaintext';

    if (path.endsWith('.sdl')) {
      language = 'sdl';
    } else if (path.endsWith('.recipe')) {
      language = 'recipe';
    }
    const theme = TabbedEditor.getThemeForLanguage(language);
    
    // Create Monaco editor instance
    const editor = monaco.editor.create(editorContainer, {
      value: content,
      language: language,
      theme: theme,
      automaticLayout: true,
      minimap: { enabled: false },
      fontSize: 14,
      fontFamily: "'Monaco', 'Menlo', 'Ubuntu Mono', monospace",
      scrollBeyondLastLine: false,
      renderWhitespace: 'selection',
      lineNumbers: 'on',
      glyphMargin: false,
      folding: true,
      lineDecorationsWidth: 0,
      lineNumbersMinChars: 3,
      readOnly: readOnly
    });

    const model = editor.getModel()!;
    
    // Track changes
    editor.onDidChangeModelContent(() => {
      const tab = this.tabs.get(tabKey);
      if (tab) {
        if (!tab.modified) {
          tab.modified = true;
          this.updateTabTitle(tabKey);
          if (this.onChange) {
            this.onChange(path, editor.getValue(), true, fsId);
          }
        }
        this.scheduleValidation(tabKey);
      }
    });

    // Add keyboard shortcuts
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => {
      this.saveTab(tabKey);
    });

    // Store tab info
    const isRecipe = path.endsWith('.recipe');
    this.tabs.set(tabKey, {
      path,
      fsId,
      fsName,
      content,
      modified: false,
      isRecipe,
      editor,
      model
    });
    this.scheduleValidation(tabKey);

    // Add editor to container
    if (this.editorContainer) {
      // Clear welcome message if this is the first tab
      if (this.tabs.size === 1) {
        this.editorContainer.innerHTML = '';
      }
      this.editorContainer.appendChild(editorContainer);
    }

    // Switch to the new tab
    this.switchToTab(tabKey);
  }

  private createTabElement(tabKey: string, path: string, fsId: string, fsName?: string) {
    if (!this.tabBar) return;
    
    const fileName = path.split('/').pop() || 'untitled';
    const tabTitle = fsName ? `${fsName}:${fileName}` : fileName;
    const tabElement = document.createElement('div');
    tabElement.className = 'tab';
    tabElement.dataset.tabKey = tabKey;
    tabElement.dataset.path = path;
    tabElement.dataset.fsId = fsId;
    
    tabElement.innerHTML = `
      <span class="tab-title text-sm text-gray-200">${tabTitle}</span>
      <button class="tab-close ml-2 text-gray-400 hover:text-gray-200" title="Close">
        <svg width="14" height="14" viewBox="0 0 16 16" fill="currentColor">
          <path d="M8 8.707l3.646 3.647.708-.707L8.707 8l3.647-3.646-.707-.708L8 7.293 4.354 3.646l-.707.708L7.293 8l-3.647 3.646.708.708L8 8.707z"/>
        </svg>
      </button>
    `;
    
    // Tab click handler
    tabElement.addEventListener('click', (e) => {
      if (!(e.target as HTMLElement).closest('.tab-close')) {
        this.switchToTab(tabKey);
      }
    });
    
    // Close button handler
    const closeBtn = tabElement.querySelector('.tab-close');
    closeBtn?.addEventListener('click', (e) => {
      e.stopPropagation();
      this.closeTab(tabKey);
    });
    
    this.tabBar.appendChild(tabElement);
  }
  
  private updateTabTitle(tabKey: string) {
    const tab = this.tabs.get(tabKey);
    if (!tab) return;

    // Update tab element
    const tabElement = this.tabBar?.querySelector(`[data-tab-key="${CSS.escape(tabKey)}"]`);
    if (tabElement) {
      const titleElement = tabElement.querySelector('.tab-title');
      if (titleElement) {
        const fileName = tab.path.split('/').pop() || 'untitled';
        const baseTitle = tab.fsName ? `${tab.fsName}:${fileName}` : fileName;
        let displayTitle = baseTitle;
        
        // Add indicators
        if (tab.isRunning) {
          displayTitle = `▶ ${displayTitle}`;
        }
        if (tab.modified) {
          displayTitle = `${displayTitle} *`;
        }
        
        titleElement.textContent = displayTitle;
      }
    }
    
    // Update dockview panel title if this is the active tab
    if (this.activeTab === tabKey && this.dockview) {
      const panel = this.dockview.getPanel('editor');
      if (panel) {
        const fileName = tab.path.split('/').pop() || 'untitled';
        const baseTitle = tab.fsName ? `${tab.fsName}:${fileName}` : fileName;
        let title = baseTitle;
        
        if (tab.isRunning) {
          title = `▶ ${title}`;
        }
        if (tab.modified) {
          title = `${title} *`;
        }
        
        panel.api.setTitle(title);
      }
    }
  }

  switchToTab(tabKey: string) {
    const tab = this.tabs.get(tabKey);
    if (!tab || !this.editorContainer) return;

    // Hide current editor
    if (this.activeTab && this.activeTab !== tabKey) {
      const currentTab = this.tabs.get(this.activeTab);
      if (currentTab?.editor) {
        // Save view state
        currentTab.viewState = currentTab.editor.saveViewState() || undefined;
        // Hide the editor container
        const currentContainer = currentTab.editor.getContainerDomNode();
        if (currentContainer) {
          currentContainer.style.display = 'none';
        }
      }
      
      // Update tab appearance
      const currentTabElement = this.tabBar?.querySelector(`[data-tab-key="${CSS.escape(this.activeTab)}"]`);
      if (currentTabElement) {
        currentTabElement.classList.remove('active');
      }
    }

    // Show new editor
    if (tab.editor) {
      const editorContainer = tab.editor.getContainerDomNode();
      if (editorContainer) {
        editorContainer.style.display = 'block';
      }
      
      // Restore view state
      if (tab.viewState) {
        tab.editor.restoreViewState(tab.viewState);
      }
      
      tab.editor.layout();
      tab.editor.focus();
    }
    
    // Update tab appearance
    const newTabElement = this.tabBar?.querySelector(`[data-tab-key="${CSS.escape(tabKey)}"]`);
    if (newTabElement) {
      newTabElement.classList.add('active');
    }

    this.activeTab = tabKey;
    this.updateTabTitle(tabKey);
    
    // Notify about tab switch
    if (this.onTabSwitch && tab) {
      this.onTabSwitch(tab.path, tab.fsId);
    }
  }

  closeTab(tabKey: string) {
    const tab = this.tabs.get(tabKey);
    if (!tab) return;

    // Check for unsaved changes
    if (tab.modified) {
      const save = confirm(`Save changes to ${tab.path}?`);
      if (save) {
        this.saveTab(tabKey);
      }
    }

    clearTimeout(tab.validateTimer);

    // Remove tab element
    const tabElement = this.tabBar?.querySelector(`[data-tab-key="${CSS.escape(tabKey)}"]`);
    if (tabElement) {
      tabElement.remove();
    }

    // Remove editor container
    if (tab.editor) {
      const editorContainer = tab.editor.getContainerDomNode();
      if (editorContainer && editorContainer.parentNode) {
        editorContainer.parentNode.removeChild(editorContainer);
      }
      tab.editor.dispose();
    }
    if (tab.model) {
      tab.model.dispose();
    }

    this.tabs.delete(tabKey);

    // Switch to another tab or show welcome
    if (this.tabs.size === 0) {
      this.showWelcome();
      this.activeTab = null;
      
      // Update panel title
      if (this.dockview) {
        const panel = this.dockview.getPanel('editor');
        if (panel) {
          panel.api.setTitle('Code Editor');
        }
      }
    } else {
      // Switch to the next tab (prefer tabs to the right)
      let nextTab: string | null = null;
      const tabKeys = Array.from(this.tabs.keys());
      const currentIndex = tabKeys.indexOf(tabKey);
      
      if (currentIndex > 0) {
        nextTab = tabKeys[currentIndex - 1];
      } else if (tabKeys.length > 0) {
        nextTab = tabKeys[0];
      }
      
      if (nextTab) {
        this.switchToTab(nextTab);
      }
    }
  }

  saveTab(tabKey: string) {
    const tab = this.tabs.get(tabKey);
    if (!tab || !tab.modified) return;

    tab.modified = false;
    this.updateTabTitle(tabKey);
    
    if (this.onChange) {
      this.onChange(tab.path, tab.editor?.getValue() || '', false, tab.fsId);
    }
  }

  getActiveTab(): string | null {
    return this.activeTab;
  }

  getActiveContent(): string | null {
    if (!this.activeTab) return null;
    const tab = this.tabs.get(this.activeTab);
    return tab?.editor?.getValue() || null;
  }

  hasUnsavedChanges(): boolean {
    for (const tab of this.tabs.values()) {
      if (tab.modified) return true;
    }
    return false;
  }

  activeTabHasUnsavedChanges(): boolean {
    if (!this.activeTab) return false;
    const tab = this.tabs.get(this.activeTab);
    return tab?.modified || false;
  }

  dispose() {
    for (const tab of this.tabs.values()) {
      clearTimeout(tab.validateTimer);
      if (tab.editor) {
        tab.editor.dispose();
      }
      if (tab.model) {
        tab.model.dispose();
      }
    }
    this.tabs.clear();
  }

  setRecipeRunning(tabKey: string, isRunning: boolean, currentLine?: number) {
    const tab = this.tabs.get(tabKey);
    if (!tab) return;
    
    console.log(`setRecipeRunning called - tabKey: ${tabKey}, isRunning: ${isRunning}, currentLine: ${currentLine}`);
    
    tab.isRunning = isRunning;
    tab.currentLine = currentLine;
    
    // Update tab title
    this.updateTabTitle(tabKey);
    
    // Update line highlighting
    if (tab.editor) {
      // Clear previous execution decorations
      if (tab.executionDecorations) {
        tab.editor.deltaDecorations(tab.executionDecorations, []);
        tab.executionDecorations = undefined;
      }
      
      // Add new decoration for current line
      if (isRunning && currentLine) {
        console.log(`Setting recipe line decoration for line ${currentLine}`);
        const newDecorations = [{
          range: new monaco.Range(currentLine, 1, currentLine, 1),
          options: {
            isWholeLine: true,
            className: 'recipe-current-line',
            glyphMarginClassName: 'recipe-current-line-glyph'
          }
        }];
        
        tab.executionDecorations = tab.editor.deltaDecorations([], newDecorations);
        console.log(`Decorations set: ${tab.executionDecorations}`);
        
        // Scroll to line
        tab.editor.revealLineInCenter(currentLine);
      }
    } else {
      console.log('No editor found for tab');
    }
  }

  getActiveTabKey(): string | null {
    return this.activeTab;
  }

  /** Validates a .sdl tab once its edits pause, and marks the errors. */
  private scheduleValidation(tabKey: string) {
    const tab = this.tabs.get(tabKey);
    if (!tab || !this.validator || !tab.path.endsWith('.sdl')) return;
    clearTimeout(tab.validateTimer);
    tab.validateTimer = setTimeout(() => this.validate(tabKey), VALIDATE_DELAY_MS);
  }

  private async validate(tabKey: string) {
    const tab = this.tabs.get(tabKey);
    const model = tab?.editor?.getModel();
    if (!tab || !model || !this.validator) return;
    const version = model.getVersionId();
    let diagnostics: EditorDiagnostic[];
    try {
      diagnostics = await this.validator(tab.path, tab.fsId, model.getValue());
    } catch (err) {
      console.warn(`[TabbedEditor] validating ${tab.path} failed:`, err);
      return;
    }
    // A newer edit has its own validation coming.
    if (model.isDisposed() || model.getVersionId() !== version) return;
    monaco.editor.setModelMarkers(model, 'sdl-validator', diagnostics.map(d => TabbedEditor.marker(model, d)));
  }

  /** Underlines the word at the diagnostic's position, or the rest of its line. */
  private static marker(model: monaco.editor.ITextModel, d: EditorDiagnostic): monaco.editor.IMarkerData {
    const line = Math.min(Math.max(d.line, 1), model.getLineCount());
    const column = Math.min(Math.max(d.column, 1), model.getLineMaxColumn(line));
    const word = model.getWordAtPosition({ lineNumber: line, column });
    const startColumn = word ? word.startColumn : column;
    let endColumn = word ? word.endColumn : model.getLineMaxColumn(line);
    if (endColumn <= startColumn) endColumn = startColumn + 1;
    return {
      severity: monaco.MarkerSeverity.Error,
      startLineNumber: line,
      startColumn,
      endLineNumber: line,
      endColumn,
      message: d.message,
      source: 'sdl',
    };
  }
}