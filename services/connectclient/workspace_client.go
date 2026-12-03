package connectclient

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/gen/go/sdl/v1/services/sdlv1connect"
)

// WorkspaceClient implements the WorkspaceService handler interface by
// calling a running `sdl serve` over Connect. This is the remote-mode
// backend. Follows the lilbattle connectclient pattern.
type WorkspaceClient struct {
	client sdlv1connect.WorkspaceServiceClient
}

// NewWorkspaceClient creates a remote workspace client for the server at
// baseURL, such as "http://localhost:6060".
func NewWorkspaceClient(baseURL string) (*WorkspaceClient, error) {
	return NewWorkspaceClientWithAuth(baseURL, "")
}

// NewWorkspaceClientWithAuth creates a remote workspace client that sends
// token as a Bearer authorization header on every call. An empty token
// sends no header.
func NewWorkspaceClientWithAuth(baseURL string, token string) (*WorkspaceClient, error) {
	var opts []connect.ClientOption
	if token != "" {
		opts = append(opts, connect.WithInterceptors(authInterceptor(token)))
	}
	return &WorkspaceClient{
		client: sdlv1connect.NewWorkspaceServiceClient(http.DefaultClient, baseURL, opts...),
	}, nil
}

func authInterceptor(token string) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set("Authorization", "Bearer "+token)
			return next(ctx, req)
		}
	}
}

// Close releases nothing: Connect clients share http.DefaultClient. It stays
// so callers can treat every backend alike.
func (c *WorkspaceClient) Close() error {
	return nil
}

// File and system management

func (c *WorkspaceClient) LoadFile(ctx context.Context, req *protos.LoadFileRequest) (*protos.LoadFileResponse, error) {
	return c.client.LoadFile(ctx, req)
}

func (c *WorkspaceClient) UseSystem(ctx context.Context, req *protos.UseSystemRequest) (*protos.UseSystemResponse, error) {
	return c.client.UseSystem(ctx, req)
}

// Generator management

func (c *WorkspaceClient) AddGenerator(ctx context.Context, req *protos.AddGeneratorRequest) (*protos.AddGeneratorResponse, error) {
	return c.client.AddGenerator(ctx, req)
}

func (c *WorkspaceClient) UpdateGenerator(ctx context.Context, req *protos.UpdateGeneratorRequest) (*protos.UpdateGeneratorResponse, error) {
	return c.client.UpdateGenerator(ctx, req)
}

func (c *WorkspaceClient) DeleteGenerator(ctx context.Context, req *protos.DeleteGeneratorRequest) (*protos.DeleteGeneratorResponse, error) {
	return c.client.DeleteGenerator(ctx, req)
}

func (c *WorkspaceClient) ListGenerators(ctx context.Context, req *protos.ListGeneratorsRequest) (*protos.ListGeneratorsResponse, error) {
	return c.client.ListGenerators(ctx, req)
}

func (c *WorkspaceClient) StartGenerator(ctx context.Context, req *protos.StartGeneratorRequest) (*protos.StartGeneratorResponse, error) {
	return c.client.StartGenerator(ctx, req)
}

func (c *WorkspaceClient) StopGenerator(ctx context.Context, req *protos.StopGeneratorRequest) (*protos.StopGeneratorResponse, error) {
	return c.client.StopGenerator(ctx, req)
}

func (c *WorkspaceClient) StartAllGenerators(ctx context.Context, req *protos.StartAllGeneratorsRequest) (*protos.StartAllGeneratorsResponse, error) {
	return c.client.StartAllGenerators(ctx, req)
}

func (c *WorkspaceClient) StopAllGenerators(ctx context.Context, req *protos.StopAllGeneratorsRequest) (*protos.StopAllGeneratorsResponse, error) {
	return c.client.StopAllGenerators(ctx, req)
}

// Metric management

func (c *WorkspaceClient) AddMetric(ctx context.Context, req *protos.AddMetricRequest) (*protos.AddMetricResponse, error) {
	return c.client.AddMetric(ctx, req)
}

func (c *WorkspaceClient) DeleteMetric(ctx context.Context, req *protos.DeleteMetricRequest) (*protos.DeleteMetricResponse, error) {
	return c.client.DeleteMetric(ctx, req)
}

func (c *WorkspaceClient) ListMetrics(ctx context.Context, req *protos.ListMetricsRequest) (*protos.ListMetricsResponse, error) {
	return c.client.ListMetrics(ctx, req)
}

func (c *WorkspaceClient) QueryMetrics(ctx context.Context, req *protos.QueryMetricsRequest) (*protos.QueryMetricsResponse, error) {
	return c.client.QueryMetrics(ctx, req)
}

// Parameters

func (c *WorkspaceClient) SetParameter(ctx context.Context, req *protos.SetParameterRequest) (*protos.SetParameterResponse, error) {
	return c.client.SetParameter(ctx, req)
}

func (c *WorkspaceClient) GetParameters(ctx context.Context, req *protos.GetParametersRequest) (*protos.GetParametersResponse, error) {
	return c.client.GetParameters(ctx, req)
}

// Diagram and flow analysis

func (c *WorkspaceClient) GetSystemDiagram(ctx context.Context, req *protos.GetSystemDiagramRequest) (*protos.GetSystemDiagramResponse, error) {
	return c.client.GetSystemDiagram(ctx, req)
}

func (c *WorkspaceClient) EvaluateFlows(ctx context.Context, req *protos.EvaluateFlowsRequest) (*protos.EvaluateFlowsResponse, error) {
	return c.client.EvaluateFlows(ctx, req)
}
