package commands

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/panyam/sdl/gen/go/sdl/v1/services/sdlv1connect"
)

// serverURL turns the --gwaddr value (":6060", "host:6060" or a full URL)
// into the base URL of the server's Connect routes.
func serverURL() string {
	addr := gatewayAddress
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return addr
	}
	if strings.HasPrefix(addr, ":") {
		addr = "localhost" + addr
	}
	return "http://" + addr
}

// withWorkspaceClient calls fn with a Connect client for the server's
// WorkspaceService and a context that times out after 10s.
func withWorkspaceClient(fn func(client sdlv1connect.WorkspaceServiceClient, ctx context.Context) error) error {
	client := sdlv1connect.NewWorkspaceServiceClient(http.DefaultClient, serverURL())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return fn(client, ctx)
}
