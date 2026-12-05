package loader

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"sync" // To handle potential concurrent loads if needed later, though starting sequential.
	"time"

	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

type FileStatus struct {
	ErrorCollector

	// The canonical path of a file
	FullPath string

	// The AST Node corresponding to this file
	FileDecl *decl.FileDecl

	// When the file was last parsed
	LastParsed time.Time

	// When the file was last validated
	LastValidated time.Time

	// Files imported from this file as an easy map
	ImportedFiles map[string]bool

	// Facts holds what the loader learned about this file's AST.
	Facts *Facts

	// SourceHash is a hash of the source this status was parsed from.
	SourceHash string

	// deps holds the status of each file this one imports, by canonical
	// path, as they were when this one loaded.
	deps map[string]*FileStatus
}

func (f *FileStatus) AddImports(imported ...string) {
	if f.ImportedFiles == nil {
		f.ImportedFiles = map[string]bool{}
	}
	for _, path := range imported {
		f.ImportedFiles[path] = true
	}
}

// Loader handles parsing and recursively loading imported SDL files.
type Loader struct {
	parser   Parser
	resolver FileResolver
	maxDepth int

	// Internal state during a load operation
	mutex        sync.Mutex // Protects shared state if concurrency is added
	fileStatuses map[string]*FileStatus
	// loadedFiles  map[string]*decl.FileDecl
	pending map[string]bool // Tracks files currently being loaded in the recursion stack for cycle detection

	// lowered holds each file's last lowered module, by canonical path, and
	// linked holds the last program FileSource linked for each root, with
	// the modules it linked (#135).
	lowered map[string]*ir.Module
	linked  map[string]linkedProgram

	// lowerings counts LowerModule calls, for tests.
	lowerings int
}

type linkedProgram struct {
	mods    []*ir.Module
	program *ir.Program
}

// NewLoader creates a new SDL loader.
// maxDepth specifies the maximum import recursion depth (0 means no limit, 1 means root only, etc.).
// Imports under "@stdlib/" and "@patterns/" resolve from the embedded standard and pattern
// libraries before resolver is consulted, so callers don't need to mount them. Use
// MountPrefix to override.
func NewLoader(parser Parser, resolver FileResolver, maxDepth int) *Loader {
	if parser == nil {
		parser = &SDLParserAdapter{}
	}
	if resolver == nil {
		resolver = NewDefaultFileResolver()
	}
	return &Loader{
		parser:       parser,
		resolver:     newPrefixResolver(resolver),
		maxDepth:     maxDepth,
		fileStatuses: make(map[string]*FileStatus),
		pending:      make(map[string]bool),
		lowered:      make(map[string]*ir.Module),
		linked:       make(map[string]linkedProgram),
	}
}

// MountPrefix serves imports that start with prefix (e.g. "@stdlib/") from fs,
// with the prefix removed from the path passed to fs. It replaces any existing
// mount for that prefix, including the embedded standard library. The longest
// matching prefix wins. Mounted files keep the import path as their canonical
// path, so the same file imported from two places is loaded once.
func (l *Loader) MountPrefix(prefix string, fs FileSystem) {
	l.resolver.(*prefixResolver).mount(prefix, fs)
}

func (l *Loader) LoadFiles(paths ...string) (allValid bool, results map[string]*FileStatus) {
	allValid = true
	results = make(map[string]*FileStatus)
	for _, filePath := range paths {
		result, err := l.LoadFile(filePath, "", 0)
		if err != nil {
			fmt.Fprintln(os.Stderr, "  Error loading file: ")
			if result == nil {
				fmt.Fprintln(os.Stderr, err)
			} else {
				for _, err := range result.Errors {
					fmt.Fprintln(os.Stderr, err)
				}
			}
			allValid = false
			continue
		}
		results[filePath] = result
	}
	return
}

// LoadFile starts loading file as the root and then recursives loads all its imports.
// Note that this stage the file is not validated.  It is only checked for parse errors.
//
// Each call reads the file and its imports again. A file whose source and
// imports are unchanged since the last call, and which has no errors, keeps
// its FileStatus, so it isn't parsed or validated again. Any other file gets
// a new FileStatus (#135).
//
// Params:
//
// filePath - Path of root to be imported.  This can be an absolute or relative path.  A relative path would be relative
// to the importerDir.  If the importerDir is empty then the current working dir is used.  When loading imported files
// the importerDir is set to the folder in which the "caller" file exists (filePath).
//
// importerDir - Directory relative to which the filePath is resolved if it is a relative path.
func (l *Loader) LoadFile(filePath string, importerPath string, depth int) (*FileStatus, error) {
	return l.load(filePath, importerPath, depth, map[string]bool{})
}

// load is LoadFile. checked holds the files this LoadFile call has already
// read, so each is read once.
func (l *Loader) load(filePath string, importerPath string, depth int, checked map[string]bool) (*FileStatus, error) {
	// 1. Check Max Depth
	// Note: depth 0 is the root, depth 1 is its direct imports, etc.
	// maxDepth 1 means only root file. maxDepth 2 means root + direct imports.
	if l.maxDepth > 0 && depth >= l.maxDepth {
		return nil, fmt.Errorf("max import depth (%d) exceeded near '%s'", l.maxDepth, filePath)
	}

	// 2. Resolve the path using the resolver to get the canonical path
	contentReader, canonicalPath, err := l.resolver.Resolve(importerPath, filePath, true)
	if err != nil {
		return nil, err
	}
	defer contentReader.Close() // Ensure the reader is closed

	// Use canonicalPath for all checks and storage from now on
	// 3. Check if already read in this call
	if checked[canonicalPath] {
		return l.fileStatuses[canonicalPath], nil
	}
	checked[canonicalPath] = true
	source, err := io.ReadAll(contentReader)
	if err != nil {
		return nil, fmt.Errorf("reading '%s': %w", canonicalPath, err)
	}
	sum := sha256.Sum256(source)
	sourceHash := hex.EncodeToString(sum[:])
	if old := l.fileStatuses[canonicalPath]; old != nil && old.SourceHash == sourceHash && !old.HasErrors() && l.importsUnchanged(old, depth, checked) {
		return old, nil
	}

	fileStatus := &FileStatus{FullPath: canonicalPath, SourceHash: sourceHash, Facts: newFacts(l.allFacts)}
	l.fileStatuses[canonicalPath] = fileStatus

	// 4. Check for circular dependency
	if l.pending[canonicalPath] {
		return nil, fmt.Errorf("circular import detected: '%s' is already being loaded", canonicalPath)
	}

	// 5. Mark as pending
	l.pending[canonicalPath] = true
	defer delete(l.pending, canonicalPath) // Ensure cleanup on return

	// 6. Parse the file content
	fileDecl, err := l.parser.Parse(bytes.NewReader(source), canonicalPath)
	if err != nil {
		var se *decl.SourceError
		if errors.As(err, &se) && se.File == "" {
			se.File = canonicalPath
		}
		fileStatus.Errors = append(fileStatus.Errors, err)
		return fileStatus, err
	}

	// 7. Store the successfully parsed file
	fileDecl.FullPath = canonicalPath
	fileStatus.FileDecl = fileDecl
	fileStatus.LastParsed = time.Now()

	// 8. Recursively load imports
	// First, call Resolve on the FileDecl itself to populate internal maps
	if err := fileDecl.Resolve(); err != nil {
		fileStatus.Errors = append(fileStatus.Errors, err)
		return fileStatus, fmt.Errorf("error resolving definitions in '%s': %w", canonicalPath, err)
	}

	// Now process imports
	imports, err := fileDecl.Imports()
	if err != nil {
		fileStatus.Errors = append(fileStatus.Errors, err)
		return fileStatus, err
	}

	fileStatus.deps = map[string]*FileStatus{}
	for _, importDecl := range imports { // Assuming FileDecl has an Imports() method
		importPathStr, err := importPath(canonicalPath, importDecl)
		if err != nil {
			fileStatus.Errors = append(fileStatus.Errors, err)
			return fileStatus, err
		}

		importedFS, err := l.load(importPathStr, canonicalPath, depth+1, checked)
		if err != nil {
			// Wrap the error to show the import chain
			err := fmt.Errorf("failed to load import '%s' from '%s': \n    %w", importPathStr, canonicalPath, err)
			fileStatus.Errors = append(fileStatus.Errors, err)
			return fileStatus, err
		}
		def, _ := importedFS.FileDecl.GetDefinition(importDecl.ImportedItem.Value)
		fileStatus.Facts.Imports.Set(importDecl, ResolvedImport{Path: importedFS.FullPath, Item: def})
		fileStatus.AddImports(importedFS.FullPath)
		fileStatus.deps[importedFS.FullPath] = importedFS
	}

	// Once imports are loaded we can perform inference and other checks on this file
	return fileStatus, nil
}

// importsUnchanged loads the files fs imports, and reports whether each
// kept the status it had when fs loaded.
func (l *Loader) importsUnchanged(fs *FileStatus, depth int, checked map[string]bool) bool {
	imports, err := fs.FileDecl.Imports()
	if err != nil {
		return false
	}
	for _, importDecl := range imports {
		path, err := importPath(fs.FullPath, importDecl)
		if err != nil {
			return false
		}
		dep, err := l.load(path, fs.FullPath, depth+1, checked)
		if err != nil || dep == nil || fs.deps[dep.FullPath] != dep {
			return false
		}
	}
	return true
}

// importPath returns the path importDecl names, as written.
func importPath(importer string, importDecl *decl.ImportDecl) (string, error) {
	if importDecl.Path == nil || LiteralValue(importDecl.Path).IsNil() {
		return "", fmt.Errorf("invalid import statement (missing path) in '%s' at pos %d", importer, importDecl.Pos())
	}
	path, ok := LiteralValue(importDecl.Path).Value.(string)
	if !ok {
		return "", fmt.Errorf("import path is not a string literal in '%s' at pos %d", importer, importDecl.Pos())
	}
	return path, nil
}

func (l *Loader) GetFileStatus(filePath string, importerPath string) *FileStatus {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	// evaluate the canonical path
	_, canonicalPath, err := l.resolver.Resolve(importerPath, filePath, false)
	if err != nil {
		return nil
	}
	fileStatus, found := l.fileStatuses[canonicalPath]
	if !found {
		return nil
	}
	return fileStatus
}

// GetAllLoadedFiles returns all files that have been loaded (including imports)
func (l *Loader) GetAllLoadedFiles() map[string]*FileStatus {
	result := make(map[string]*FileStatus)
	for path, status := range l.fileStatuses {
		result[path] = status
	}
	return result
}

// Validates an already loaded file
// Performs all kinds of static checks like type checking/inference etc
// If the file is not loaded it is also loaded.
// Validation for any imports from this file are also kicked off if they are not already validated.
func (l *Loader) Validate(fs *FileStatus) bool {
	// First the imports, then the components and then the system decls
	return l.validateFileDecl(fs, fs.FileDecl, make(map[string]bool))
}

func (l *Loader) validateFileDecl(fs *FileStatus, fileDecl *decl.FileDecl, visitedFiles map[string]bool) bool {
	if fs.HasErrors() {
		log.Printf("File %s has pre-existing errors. Cannot validate.", fs.FullPath)
		return false
	}
	if !fs.LastValidated.IsZero() {
		return true
	}
	if visitedFiles[fs.FullPath] {
		err := fmt.Errorf("circular import detected involving %s during validation", fs.FullPath)
		fs.AddErrors(err)
		log.Println(err)
		return false
	}
	visitedFiles[fs.FullPath] = true
	defer delete(visitedFiles, fs.FullPath)

	// Validate imported files first
	resolvedImports, err := fileDecl.Imports() // Returns map[alias]*ImportDecl
	if err != nil {
		fs.AddErrors(fmt.Errorf("%s: error getting imports for validation: %w", decl.DisplayPath(fs.FullPath), err))
		log.Println(fs.Errors[len(fs.Errors)-1])
		return false
	}

	for alias, importDeclNode := range resolvedImports {
		// Ensure import path is valid string
		importPathValue := LiteralValue(importDeclNode.Path)
		if importPathValue.IsNil() {
			err := fmt.Errorf("%s: import for alias '%s' has nil path value", decl.DisplayPath(fs.FullPath), alias)
			fs.AddErrors(err)
			log.Println(err)
			// Potentially return false or continue to collect more errors
			continue
		}
		importPathStr, ok := importPathValue.Value.(string)
		if !ok {
			err := fmt.Errorf("%s: import path for alias '%s' is not a string: %T", decl.DisplayPath(fs.FullPath), alias, importPathValue.Value)
			fs.AddErrors(err)
			log.Println(err)
			continue
		}

		importedFS := l.GetFileStatus(importPathStr, fs.FullPath)
		if importedFS == nil {
			// This should ideally not happen if LoadFile worked, but defensive.
			err := fmt.Errorf("%s: could not find loaded file status for import '%s' (alias '%s')", decl.DisplayPath(fs.FullPath), importPathStr, alias)
			fs.AddErrors(err)
			log.Println(err)
			return false // Cannot proceed without the imported file's status
		}
		if !l.Validate(importedFS) { // Recursive call
			fs.AddErrors(fmt.Errorf("%s: import %q failed: %w", decl.DisplayPath(fs.FullPath), importPathStr, errors.Join(importedFS.Errors...)))
			// Even if an import fails, continue validating other imports and then this file to collect all errors.
			// The final return false will propagate.
		}
	}

	// If any import validation failed and added errors to fs, return false now.
	if fs.HasErrors() {
		return false
	}

	// Create a new scope for the current file's inference.
	currentScope := value.NewEnv[decl.Node](nil) // Our TypeScope, assuming Node can hold various decl types

	// First add imports
	l.AddImportedAliasesToScope(fs, currentScope)

	// then add fileDecl's internal decls
	errs := addFileToScope(fileDecl, currentScope)
	fs.AddErrors(errs...)

	// If any errors were added during scope population, bail before inference.
	if fs.HasErrors() {
		return false
	}

	// Now, call InferTypesForFile with the populated scope
	// Assuming decl.InferTypesForFile signature: func(file *decl.FileDecl, typeEnv *value.Env[decl.Node]) []error
	// PP(fileDecl)
	inf := NewInference(fs.FullPath, fileDecl, fs.Facts)
	inf.MaxErrors = 1
	evalUntilFirstError(inf, currentScope)
	for _, err := range inf.Errors {
		if se, ok := err.(*decl.SourceError); ok && se.File == "" {
			se.File = fs.FullPath
		}
	}
	fs.AddErrors(inf.Errors...)

	if !fs.HasErrors() {
		fs.LastValidated = time.Now()
	}

	return !fs.HasErrors()
}

// evalUntilFirstError runs inference, which stops at its first error by
// panicking with errorLimit. The error is already in inf.Errors.
func evalUntilFirstError(inf *Inference, scope *value.Env[decl.Node]) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(errorLimit); !ok {
				panic(r)
			}
		}
	}()
	inf.Eval(scope)
}

func (l *Loader) AddImportedAliasesToScope(fs *FileStatus, currentScope *value.Env[decl.Node]) {
	fileDecl := fs.FileDecl
	// 2. Add imported symbols to the scope, respecting aliases
	resolvedImportsAfterLocal, err := fileDecl.Imports()
	if err != nil {
		fs.AddErrors(fmt.Errorf("%s: error re-getting resolved imports for scope population: %w", decl.DisplayPath(fs.FullPath), err))
		return
	}

	for aliasName, importDeclNode := range resolvedImportsAfterLocal {
		importedItemOriginalName := importDeclNode.ImportedItem.Value
		importPathValue := LiteralValue(importDeclNode.Path)
		importPathStr, _ := importPathValue.Value.(string) // Already checked validity

		importedFS := l.GetFileStatus(importPathStr, fs.FullPath)
		if importedFS == nil || importedFS.FileDecl == nil {
			fs.AddErrors(fmt.Errorf("%s: internal error - imported file %s not found or parsed", decl.DisplayPath(fs.FullPath), importPathStr))
			continue
		}

		if importedFS.HasErrors() {
			fs.AddErrors(fmt.Errorf("%s: cannot import from '%s' (alias '%s') because it has validation errors", decl.DisplayPath(fs.FullPath), importPathStr, aliasName))
			continue
		}

		// Use GetDefinition to find the imported symbol
		def, err := importedFS.FileDecl.GetDefinition(importedItemOriginalName)
		if err != nil {
			fs.AddErrors(fmt.Errorf("%s: error getting definition for '%s' from '%s': %w", decl.DisplayPath(fs.FullPath), importedItemOriginalName, importPathStr, err))
			continue
		}

		foundSymbol := false
		if def != nil {
			// Check for alias collision in the current scope
			if existingRef := currentScope.GetRef(aliasName); existingRef != nil {
				fs.AddErrors(fmt.Errorf("%s: import alias '%s' for '%s' from '%s' conflicts with an existing symbol",
					decl.DisplayPath(fs.FullPath), aliasName, importedItemOriginalName, importPathStr))
				continue // Skip this import due to conflict
			}

			// Check if the definition type is importable and add to scope
			switch d := def.(type) {
			case *decl.EnumDecl, *decl.ComponentDecl, *decl.AggregatorDecl, *decl.MethodDecl:
				currentScope.Set(aliasName, d)
				foundSymbol = true
			default:
				// The type is not importable, error will be reported below
			}
		}

		// Report error if symbol was not found or not an importable type
		if !foundSymbol {
			fs.AddErrors(fmt.Errorf("%s: imported symbol '%s' (aliased as '%s') not found in '%s' or is not an importable type",
				decl.DisplayPath(fs.FullPath), importedItemOriginalName, aliasName, importPathStr))
		}
	}
}

// allFacts lists every loaded file's Facts.
func (l *Loader) allFacts() []*Facts {
	out := make([]*Facts, 0, len(l.fileStatuses))
	for _, fs := range l.fileStatuses {
		out = append(out, fs.Facts)
	}
	return out
}
