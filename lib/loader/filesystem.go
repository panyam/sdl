package loader

import (
	"context"
	"io/fs"
	pathpkg "path"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// FileSystem interface provides an abstraction for file operations
// that can work in different environments (local disk, HTTP, memory, etc.)
type FileSystem interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
	ListFiles(dir string) ([]string, error)
	Exists(path string) bool
	IsReadOnly() bool
}

// CompositeFS allows multiple file systems to be composed with different mount points
type CompositeFS struct {
	mu          sync.RWMutex
	filesystems map[string]FileSystem
	fallback    FileSystem
}

func NewCompositeFS() *CompositeFS {
	return &CompositeFS{
		filesystems: make(map[string]FileSystem),
	}
}

func (c *CompositeFS) SetFallback(fs FileSystem) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fallback = fs
}

func (c *CompositeFS) Mount(prefix string, fs FileSystem) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.filesystems[prefix] = fs
}

func (c *CompositeFS) findFS(path string) (FileSystem, string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	// Check for longest prefix match
	var bestMatch string
	var bestFS FileSystem
	
	for prefix, fs := range c.filesystems {
		if strings.HasPrefix(path, prefix) && len(prefix) > len(bestMatch) {
			bestMatch = prefix
			bestFS = fs
		}
	}
	
	if bestFS != nil {
		// Strip the mount prefix so the underlying FS sees paths relative to its root.
		// Exception: URL-based mounts (containing "://") keep the full path because
		// their FS implementations (HTTPFileSystem, GitHubFS) expect full URLs.
		adjustedPath := path
		if !strings.Contains(bestMatch, "://") && !strings.Contains(bestMatch, ".com/") {
			adjustedPath = strings.TrimPrefix(path, bestMatch)
		}
		return bestFS, adjustedPath
	}
	
	// Use fallback if available
	if c.fallback != nil {
		return c.fallback, path
	}
	
	return nil, path
}

func (c *CompositeFS) ReadFile(path string) ([]byte, error) {
	fs, adjustedPath := c.findFS(path)
	if fs == nil {
		return nil, fmt.Errorf("no filesystem mounted for path: %s", path)
	}
	return fs.ReadFile(adjustedPath)
}

func (c *CompositeFS) WriteFile(path string, data []byte) error {
	fs, adjustedPath := c.findFS(path)
	if fs == nil {
		return fmt.Errorf("no filesystem mounted for path: %s", path)
	}
	return fs.WriteFile(adjustedPath, data)
}

func (c *CompositeFS) ListFiles(dir string) ([]string, error) {
	fs, adjustedPath := c.findFS(dir)
	if fs == nil {
		return nil, fmt.Errorf("no filesystem mounted for path: %s", dir)
	}
	return fs.ListFiles(adjustedPath)
}

func (c *CompositeFS) Exists(path string) bool {
	fs, adjustedPath := c.findFS(path)
	if fs == nil {
		return false
	}
	return fs.Exists(adjustedPath)
}

func (c *CompositeFS) IsReadOnly() bool {
	// CompositeFS is writable if any mounted filesystem is writable
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	for _, fs := range c.filesystems {
		if !fs.IsReadOnly() {
			return false
		}
	}
	
	if c.fallback != nil {
		return c.fallback.IsReadOnly()
	}
	
	return true
}

// LocalFS implements FileSystem using the local disk
type LocalFS struct {
	basePath string
	readOnly bool
}

func NewLocalFS(basePath string) *LocalFS {
	return &LocalFS{basePath: basePath, readOnly: false}
}

func NewReadOnlyLocalFS(basePath string) *LocalFS {
	return &LocalFS{basePath: basePath, readOnly: true}
}

func (l *LocalFS) resolvePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(l.basePath, path)
}

func (l *LocalFS) ReadFile(path string) ([]byte, error) {
	fullPath := l.resolvePath(path)
	return os.ReadFile(fullPath)
}

func (l *LocalFS) WriteFile(path string, data []byte) error {
	if l.readOnly {
		return fmt.Errorf("filesystem is read-only")
	}
	fullPath := l.resolvePath(path)
	dir := filepath.Dir(fullPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return os.WriteFile(fullPath, data, 0644)
}

func (l *LocalFS) ListFiles(dir string) ([]string, error) {
	fullPath := l.resolvePath(dir)
	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return nil, err
	}
	
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	return files, nil
}

func (l *LocalFS) Exists(path string) bool {
	fullPath := l.resolvePath(path)
	_, err := os.Stat(fullPath)
	return err == nil
}

func (l *LocalFS) IsReadOnly() bool {
	return l.readOnly
}

// MemoryFS implements an in-memory file system
type MemoryFS struct {
	mu    sync.RWMutex
	files map[string][]byte
}

func NewMemoryFS() *MemoryFS {
	return &MemoryFS{
		files: make(map[string][]byte),
	}
}

func (m *MemoryFS) ReadFile(path string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	data, exists := m.files[path]
	if !exists {
		return nil, fmt.Errorf("file not found: %s", path)
	}
	return append([]byte(nil), data...), nil // Return a copy
}

func (m *MemoryFS) WriteFile(path string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	m.files[path] = append([]byte(nil), data...) // Store a copy
	return nil
}

func (m *MemoryFS) ListFiles(dir string) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	var files []string
	for path := range m.files {
		if strings.HasPrefix(path, dir) {
			files = append(files, path)
		}
	}
	return files, nil
}

func (m *MemoryFS) Exists(path string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	_, exists := m.files[path]
	return exists
}

func (m *MemoryFS) IsReadOnly() bool {
	return false // MemoryFS is always writable
}

// PreloadFiles adds files to the memory filesystem
func (m *MemoryFS) PreloadFiles(files map[string][]byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	for path, content := range files {
		m.files[path] = append([]byte(nil), content...)
	}
}

// Fetcher reads the body of a URL. It returns an error for a non-2xx status,
// so a caller never mistakes an error page for a file. The server passes one
// backed by http.Client (lib/loader/httpfetch), and the wasm worker one backed
// by the browser's fetch, so the worker links no net/http (#127).
type Fetcher interface {
	Fetch(ctx context.Context, url string) ([]byte, error)
}

// HTTPFileSystem fetches files over HTTP
type HTTPFileSystem struct {
	baseURL string
	fetcher Fetcher
	cache   sync.Map // path -> []byte
}

// NewHTTPFileSystem reads paths under baseURL, or absolute http(s) URLs as
// they are, through f, and caches each file it reads.
func NewHTTPFileSystem(baseURL string, f Fetcher) *HTTPFileSystem {
	return &HTTPFileSystem{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		fetcher: f,
	}
}

func (h *HTTPFileSystem) ReadFile(path string) ([]byte, error) {
	// Check cache first
	if cached, ok := h.cache.Load(path); ok {
		return cached.([]byte), nil
	}
	
	// Construct URL
	url := path
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		url = h.baseURL + "/" + strings.TrimPrefix(path, "/")
	}
	
	data, err := h.fetcher.Fetch(context.Background(), url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch %s: %w", url, err)
	}
	
	// Cache the result
	h.cache.Store(path, data)
	
	return data, nil
}

func (h *HTTPFileSystem) WriteFile(path string, data []byte) error {
	return fmt.Errorf("HTTP filesystem is read-only")
}

func (h *HTTPFileSystem) ListFiles(dir string) ([]string, error) {
	// Could implement if server provides directory listing
	return nil, fmt.Errorf("directory listing not supported for HTTP filesystem")
}

func (h *HTTPFileSystem) Exists(path string) bool {
	// Would need to make a HEAD request to check
	_, err := h.ReadFile(path)
	return err == nil
}

func (h *HTTPFileSystem) IsReadOnly() bool {
	return true // HTTPFileSystem is always read-only
}

// ClearCache clears the HTTP cache
func (h *HTTPFileSystem) ClearCache() {
	h.cache = sync.Map{}
}

// GitHubFS provides access to GitHub raw files
type GitHubFS struct {
	httpFS *HTTPFileSystem
}

// NewGitHubFS reads github.com/<user>/<repo>/<file> from the repo's main
// branch on raw.githubusercontent.com, through f.
func NewGitHubFS(f Fetcher) *GitHubFS {
	return &GitHubFS{
		httpFS: NewHTTPFileSystem("https://raw.githubusercontent.com", f),
	}
}

func (g *GitHubFS) transformPath(path string) string {
	// Transform github.com/user/repo/file.sdl to raw URL
	if strings.HasPrefix(path, "github.com/") {
		parts := strings.SplitN(path[11:], "/", 3)
		if len(parts) >= 3 {
			// Assume main branch if not specified
			return fmt.Sprintf("/%s/%s/main/%s", parts[0], parts[1], parts[2])
		}
	}
	return path
}

func (g *GitHubFS) ReadFile(path string) ([]byte, error) {
	return g.httpFS.ReadFile(g.transformPath(path))
}

func (g *GitHubFS) WriteFile(path string, data []byte) error {
	return fmt.Errorf("GitHub filesystem is read-only")
}

func (g *GitHubFS) ListFiles(dir string) ([]string, error) {
	return nil, fmt.Errorf("directory listing not supported for GitHub filesystem")
}

func (g *GitHubFS) Exists(path string) bool {
	_, err := g.ReadFile(path)
	return err == nil
}

func (g *GitHubFS) IsReadOnly() bool {
	return true // GitHubFS is always read-only
}
// FSFileSystem is a read-only FileSystem over an fs.FS. A leading "/" in a path
// is ignored, so a CompositeFS mount can hand it the paths it strips to.
type FSFileSystem struct {
	fsys fs.FS
}

// NewFSFileSystem serves fsys as a read-only FileSystem.
func NewFSFileSystem(fsys fs.FS) *FSFileSystem {
	return &FSFileSystem{fsys: fsys}
}

func (f *FSFileSystem) name(p string) string {
	n := strings.TrimPrefix(pathpkg.Clean("/"+p), "/")
	if n == "" {
		return "."
	}
	return n
}

func (f *FSFileSystem) ReadFile(path string) ([]byte, error) {
	return fs.ReadFile(f.fsys, f.name(path))
}

func (f *FSFileSystem) WriteFile(path string, data []byte) error {
	return fmt.Errorf("%s: read-only filesystem", path)
}

func (f *FSFileSystem) ListFiles(dir string) ([]string, error) {
	entries, err := fs.ReadDir(f.fsys, f.name(dir))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

func (f *FSFileSystem) Exists(path string) bool {
	_, err := fs.Stat(f.fsys, f.name(path))
	return err == nil
}

func (f *FSFileSystem) IsReadOnly() bool { return true }

// FetchFunc lets a plain function, such as goapplib's wasmhost.Fetch, serve as
// a Fetcher.
type FetchFunc func(ctx context.Context, url string) ([]byte, error)

// Fetch calls f.
func (f FetchFunc) Fetch(ctx context.Context, url string) ([]byte, error) { return f(ctx, url) }
