package presenterhost

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/panyam/goapplib/wasmhost"
	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/gen/go/sdl/v1/services/sdlv1connect"
	"github.com/panyam/sdl/lib/loader/httpfetch"
	"github.com/panyam/sdl/lib/stdlib"
	"github.com/stretchr/testify/require"
)

// startHost serves the presenter in a wasmhost.Host and returns connect-go's
// client for it, so each test checks the hand-written Connect answers against
// connect-go's own (#127). The client sends JSON, as the page does.
func startHost(t *testing.T, designs map[string][]byte) sdlv1connect.WorkspacePresenterClient {
	t.Helper()
	client, _ := startHostWithFiles(t, designs)
	return client
}

// startHostWithFiles is startHost, and also returns the host, so a test can
// change the designs the way the page does.
func startHostWithFiles(t *testing.T, designs map[string][]byte) (sdlv1connect.WorkspacePresenterClient, *wasmhost.Host) {
	t.Helper()
	h := wasmhost.New("sdl")
	h.Handle(Handler(h, httpfetch.New()))
	require.NoError(t, h.Mount(DesignsMount, designs))
	return sdlv1connect.NewWorkspacePresenterClient(&http.Client{Transport: hostTransport{h}}, "http://worker", connect.WithProtoJSON()), h
}

// hostTransport sends each request through Host.DoStream, the path a page's
// workerFetch takes, so streamed responses arrive chunk by chunk as they do there.
type hostTransport struct{ h *wasmhost.Host }

func (t hostTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		body = b
	}
	pr, pw := io.Pipe()
	started := make(chan *http.Response, 1)
	go func() {
		res, err := t.h.DoStream(req.Context(), wasmhost.Request{Method: req.Method, URL: req.URL.RequestURI(), Header: toWasmHeader(req.Header), Body: body}, func(c wasmhost.Chunk) {
			if c.Status != 0 {
				started <- &http.Response{StatusCode: c.Status, Header: toHTTPHeader(c.Header), Body: pr, Request: req}
			}
			pw.Write(c.Body)
		})
		select {
		case started <- &http.Response{StatusCode: res.Status, Header: toHTTPHeader(res.Header), Body: pr, Request: req}:
		default:
		}
		if err == nil {
			_, err = pw.Write(res.Body)
		}
		pw.CloseWithError(err)
	}()
	return <-started, nil
}

func toWasmHeader(h http.Header) wasmhost.Header {
	out := wasmhost.Header{}
	for k, vs := range h {
		for _, v := range vs {
			out.Add(k, v)
		}
	}
	return out
}

func toHTTPHeader(h wasmhost.Header) http.Header {
	out := http.Header{}
	for k, vs := range h {
		for _, v := range vs {
			out.Add(k, v)
		}
	}
	return out
}

// watch collects WatchWorkspace events until want reports true or the wait ends.
func watch(t *testing.T, client sdlv1connect.WorkspacePresenterClient, want func([]*protos.WorkspaceEvent) bool) []*protos.WorkspaceEvent {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := client.WatchWorkspace(ctx, &protos.WatchWorkspaceRequest{})
	require.NoError(t, err)
	var got []*protos.WorkspaceEvent
	for stream.Receive() {
		got = append(got, stream.Msg())
		if want(got) {
			return got
		}
	}
	t.Fatalf("stream ended before the expected events (err %v), got %d events", stream.Err(), len(got))
	return nil
}

func has(events []*protos.WorkspaceEvent, match func(*protos.WorkspaceEvent) bool) bool {
	for _, ev := range events {
		if match(ev) {
			return true
		}
	}
	return false
}

func loadedUberMVP(events []*protos.WorkspaceEvent) bool {
	return has(events, func(ev *protos.WorkspaceEvent) bool { return ev.GetSystemChanged().GetSystemName() == "UberMVP" }) &&
		has(events, func(ev *protos.WorkspaceEvent) bool { return ev.GetUpdateDiagram().GetDiagram() != nil }) &&
		has(events, func(ev *protos.WorkspaceEvent) bool { return ev.GetUpdateGenerator().GetName() == "baseline" })
}

// The page mounts a design, asks the presenter to load it, and gets the
// system, diagram and generators back on the WatchWorkspace stream (#53).
func TestDesignLoadsAndStreamsToThePage(t *testing.T) {
	mvp, err := os.ReadFile("../../examples/uber/mvp.sdl")
	require.NoError(t, err)
	client := startHost(t, map[string][]byte{"UberMVP.sdl": mvp})
	ctx := context.Background()

	_, err = client.Initialize(ctx, &protos.InitializePresenterRequest{WorkspaceId: "uber"})
	require.NoError(t, err)
	_, err = client.FileSelected(ctx, &protos.FileSelectedRequest{WorkspaceId: "uber", FilePath: "/designs/UberMVP.sdl"})
	require.NoError(t, err)

	watch(t, client, loadedUberMVP)
}

// A design that imports by URL loads: the fetch happens on the request's own
// goroutine, which in the browser is what keeps it from deadlocking (#53).
func TestDesignImportingAURLLoads(t *testing.T) {
	lib := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(stdlib.Files()["common.sdl"])
	}))
	defer lib.Close()
	mvp, err := os.ReadFile("../../examples/uber/mvp.sdl")
	require.NoError(t, err)
	design := strings.ReplaceAll(string(mvp), `"@stdlib/common.sdl"`, `"`+lib.URL+`/common.sdl"`)
	require.NotEqual(t, string(mvp), design)

	client := startHost(t, map[string][]byte{"UberMVP.sdl": []byte(design)})
	_, err = client.FileSelected(context.Background(), &protos.FileSelectedRequest{FilePath: "/designs/UberMVP.sdl"})
	require.NoError(t, err)
	watch(t, client, loadedUberMVP)
}

// The page saves an edited design: it adds the new source to the designs
// mount and calls FileSaved. The active system rebuilds from the new source
// (#135).
func TestSavedDesignReloads(t *testing.T) {
	mvp, err := os.ReadFile("../../examples/uber/mvp.sdl")
	require.NoError(t, err)
	client, h := startHostWithFiles(t, map[string][]byte{"UberMVP.sdl": mvp})
	ctx := context.Background()
	_, err = client.FileSelected(ctx, &protos.FileSelectedRequest{FilePath: "/designs/UberMVP.sdl"})
	require.NoError(t, err)
	watch(t, client, loadedUberMVP)

	edited := strings.ReplaceAll(string(mvp), `"baseline"`, `"surge"`)
	require.NotEqual(t, string(mvp), edited)
	require.NoError(t, h.Add(DesignsMount, map[string][]byte{"UberMVP.sdl": []byte(edited)}))
	_, err = client.FileSaved(ctx, &protos.FileSavedRequest{FilePath: "/designs/UberMVP.sdl"})
	require.NoError(t, err)

	watch(t, client, func(events []*protos.WorkspaceEvent) bool {
		return has(events, func(ev *protos.WorkspaceEvent) bool { return ev.GetUpdateGenerator().GetName() == "surge" })
	})
}

// The page saves a design that another loaded design imports, and the
// importer no longer type-checks. The importer's active system stops, and
// the page gets a warning naming it (#181).
func TestSavingAnImportedDesignStopsItsImporter(t *testing.T) {
	a := []byte("import Store from \"./b.sdl\"\ncomponent App {\n  uses s = Store()\n  method Run() Int { return s.Get() }\n}\nsystem A(app App) {}\n")
	b := []byte("component Store {\n  method Get() Int { return 1 }\n}\n")
	client, h := startHostWithFiles(t, map[string][]byte{"a.sdl": a, "b.sdl": b})
	ctx := context.Background()
	for _, path := range []string{"/designs/a.sdl", "/designs/b.sdl"} {
		_, err := client.FileSelected(ctx, &protos.FileSelectedRequest{FilePath: path})
		require.NoError(t, err)
	}
	watch(t, client, func(events []*protos.WorkspaceEvent) bool {
		return has(events, func(ev *protos.WorkspaceEvent) bool { return ev.GetSystemChanged().GetSystemName() == "A" })
	})

	require.NoError(t, h.Add(DesignsMount, map[string][]byte{"b.sdl": []byte("component Store {\n  method Fetch() Int { return 2 }\n}\n")}))
	_, err := client.FileSaved(ctx, &protos.FileSavedRequest{FilePath: "/designs/b.sdl"})
	require.NoError(t, err)

	watch(t, client, func(events []*protos.WorkspaceEvent) bool {
		return has(events, func(ev *protos.WorkspaceEvent) bool {
			return ev.GetSystemChanged() != nil && ev.GetSystemChanged().GetSystemName() == ""
		}) && has(events, func(ev *protos.WorkspaceEvent) bool {
			m := ev.GetLogMessage()
			return m.GetLevel() == "warning" && strings.Contains(m.GetMessage(), "/designs/a.sdl") && strings.Contains(m.GetMessage(), "'Get' not found")
		})
	})
}
