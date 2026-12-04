package presenterhost

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"connectrpc.com/connect"
	"github.com/panyam/goapplib/wasmhost"
	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	svcprotos "github.com/panyam/sdl/gen/go/sdl/v1/services"
	"github.com/panyam/sdl/gen/go/sdl/v1/services/sdlv1connect"
	"github.com/panyam/sdl/services"
	"github.com/stretchr/testify/require"
)

func TestEveryPresenterProcedureHasARoute(t *testing.T) {
	routes := presenterRoutes(services.NewWorkspacePresenter(nil))
	methods := svcprotos.File_sdl_v1_services_presenter_proto.Services().ByName("WorkspacePresenter").Methods()
	require.Equal(t, methods.Len(), len(routes))
	for i := range methods.Len() {
		m := methods.Get(i)
		require.Contains(t, routes, string(m.Name()))
	}
}

func TestErrorsCarryTheirConnectCode(t *testing.T) {
	mvp, err := os.ReadFile("../../examples/uber/mvp.sdl")
	require.NoError(t, err)
	client := startHost(t, map[string][]byte{"UberMVP.sdl": mvp})
	ctx := context.Background()
	_, err = client.FileSelected(ctx, &protos.FileSelectedRequest{FilePath: "/designs/UberMVP.sdl"})
	require.NoError(t, err)

	_, err = client.AddMetric(ctx, &protos.AddMetricRequest{Metric: &protos.Metric{Name: "lat"}})
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	require.ErrorContains(t, err, "component cannot be empty")
}

func TestStreamErrorsCarryTheirConnectCode(t *testing.T) {
	h := wasmhost.New("sdl")
	h.Handle(&connectHandler{prefix: "/sdl.v1.WorkspacePresenter/", routes: presenterRoutes(services.NewWorkspacePresenter(nil))})
	client := sdlv1connect.NewWorkspacePresenterClient(&http.Client{Transport: hostTransport{h}}, "http://worker", connect.WithProtoJSON())

	stream, err := client.WatchWorkspace(context.Background(), &protos.WatchWorkspaceRequest{})
	require.NoError(t, err)
	require.False(t, stream.Receive())
	require.Equal(t, connect.CodeUnimplemented, connect.CodeOf(stream.Err()))
	require.ErrorContains(t, stream.Err(), services.ErrNoEventStream.Error())
}

func TestUnknownProcedureIsUnimplemented(t *testing.T) {
	h := wasmhost.New("sdl")
	h.Handle(Handler(h, nil))
	res, err := h.Do(context.Background(), wasmhost.Request{
		Method: "POST", URL: "/sdl.v1.WorkspacePresenter/Nope",
		Header: wasmhost.Header{"content-type": {"application/json"}}, Body: []byte("{}"),
	})
	require.NoError(t, err)
	require.Equal(t, 501, res.Status)
	var body wireError
	require.NoError(t, json.Unmarshal(res.Body, &body))
	require.Equal(t, "unimplemented", body.Code)
}

func TestNoActiveSystemIsAFailedPrecondition(t *testing.T) {
	client := startHost(t, nil)
	_, err := client.AddMetric(context.Background(), &protos.AddMetricRequest{Metric: &protos.Metric{Name: "lat"}})
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	require.ErrorContains(t, err, "no active system")
}

func TestBinaryProtoIsUnsupported(t *testing.T) {
	h := wasmhost.New("sdl")
	h.Handle(Handler(h, nil))
	for proc, contentType := range map[string]string{
		"Initialize":     "application/proto",
		"WatchWorkspace": "application/connect+proto",
	} {
		res, err := h.Do(context.Background(), wasmhost.Request{
			Method: "POST", URL: "/sdl.v1.WorkspacePresenter/" + proc,
			Header: wasmhost.Header{"content-type": {contentType}},
		})
		require.NoError(t, err)
		require.Equal(t, 415, res.Status, proc)
		require.Contains(t, res.Header.Get("accept-post"), "json", proc)
	}
}
