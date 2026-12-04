// Package httpfetch is the loader's Fetcher over net/http, for the server and
// native tools. The wasm worker must not import it, or it links net/http (#127).
package httpfetch

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

// Fetcher implements loader.Fetcher with an http.Client.
type Fetcher struct {
	Client *http.Client
}

// New returns a Fetcher on http.DefaultClient.
func New() *Fetcher {
	return &Fetcher{Client: http.DefaultClient}
}

// Fetch GETs url and returns its body. A status other than 200 is an error
// that names the status.
func (f *Fetcher) Fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}
	return data, nil
}
