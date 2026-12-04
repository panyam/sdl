package loader

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type fakeFetcher struct {
	files map[string]string
	urls  []string
}

func (f *fakeFetcher) Fetch(_ context.Context, url string) ([]byte, error) {
	f.urls = append(f.urls, url)
	if body, ok := f.files[url]; ok {
		return []byte(body), nil
	}
	return nil, errors.New("HTTP 404 Not Found")
}

func TestHTTPFileSystemFetchesOnceUnderItsBaseURL(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"https://example.com/lib/a.sdl": "component A {}"}}
	h := NewHTTPFileSystem("https://example.com/lib/", f)

	for range 2 {
		data, err := h.ReadFile("/a.sdl")
		require.NoError(t, err)
		require.Equal(t, "component A {}", string(data))
	}
	require.Equal(t, []string{"https://example.com/lib/a.sdl"}, f.urls)
}

func TestHTTPFileSystemReadsAbsoluteURLsAsTheyAre(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"http://other.test/b.sdl": "component B {}"}}
	data, err := NewHTTPFileSystem("", f).ReadFile("http://other.test/b.sdl")
	require.NoError(t, err)
	require.Equal(t, "component B {}", string(data))
}

func TestHTTPFileSystemReturnsTheFetchError(t *testing.T) {
	f := &fakeFetcher{}
	h := NewHTTPFileSystem("https://example.com", f)
	_, err := h.ReadFile("missing.sdl")
	require.EqualError(t, err, "failed to fetch https://example.com/missing.sdl: HTTP 404 Not Found")
	require.False(t, h.Exists("missing.sdl"))
}

func TestGitHubFSReadsFromTheMainBranch(t *testing.T) {
	f := &fakeFetcher{files: map[string]string{"https://raw.githubusercontent.com/u/r/main/lib/c.sdl": "component C {}"}}
	data, err := NewGitHubFS(f).ReadFile("github.com/u/r/lib/c.sdl")
	require.NoError(t, err)
	require.Equal(t, "component C {}", string(data))
}
