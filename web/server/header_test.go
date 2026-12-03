package server

import (
	"io"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Pages render goapplib's header with sdl's logo and nav, and sdl has no
// logins, so neither the header nor the drawer links to them (#96).
func TestPagesUseGoapplibHeaderWithoutAuth(t *testing.T) {
	wd, _ := os.Getwd()
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(wd) })

	app, _, err := NewSdlApp("localhost:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Handler())
	defer srv.Close()

	activeTab := regexp.MustCompile(`<a href="/workspaces/" class="navigation-tab active">\s*Workspaces\s*</a>`)
	for _, path := range []string{"/workspaces/", "/workspaces/new"} {
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		html := string(body)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: status %d\n%s", path, resp.StatusCode, html)
		}

		for _, want := range []string{`id="header-actions-drawer"`, `id="header-actions-menu-btn"`, `id="theme-toggle-button"`, `>SDL</span>`} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: missing %s", path, want)
			}
		}
		if !activeTab.MatchString(html) {
			t.Errorf("%s: no active Workspaces navigation tab", path)
		}
		for _, auth := range []string{`href="/login"`, `href="/profile"`, `href="/auth/logout"`} {
			if strings.Contains(html, auth) {
				t.Errorf("%s: links to %s", path, auth)
			}
		}
	}
}
