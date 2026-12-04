package services

import (
	"connectrpc.com/connect"
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/lib/runtime"
)

// WorkspacePresenter is the P in Model-View-Presenter for workspaces.
// It holds a DevEnv runtime instance and implements WorkspacePresenterServer
// (proto-generated). The presenter bridges user interactions (from the page)
// to the runtime (DevEnv), similar to lilbattle's GameViewPresenter.
//
// Not WASM-tagged — the presenter logic is the same for browser and CLI.
// The browser's page is WorkspaceEvents, streamed by WatchWorkspace (#53).
type WorkspacePresenter struct {
	DevEnv *DevEnv
	// Events feeds WatchWorkspace. Set it to the WorkspaceEvents given to
	// DevEnv.SetPage; while it is nil, WatchWorkspace is unimplemented.
	Events      *WorkspaceEvents
	initialized bool
}

// NewWorkspacePresenter creates a presenter wired to a DevEnv instance.
func NewWorkspacePresenter(devEnv *DevEnv) *WorkspacePresenter {
	return &WorkspacePresenter{DevEnv: devEnv}
}

// ============================================================================
// CanvasViewPresenterServer implementation — handle commands from browser
// ============================================================================

func (p *WorkspacePresenter) Initialize(ctx context.Context, req *protos.InitializePresenterRequest) (*protos.InitializePresenterResponse, error) {
	p.initialized = true
	return &protos.InitializePresenterResponse{
		Success:          true,
		WorkspaceId:      "default",
		AvailableSystems: systemNamesToInfos(p.DevEnv.AvailableSystems()),
	}, nil
}

func (p *WorkspacePresenter) ClientReady(ctx context.Context, req *protos.ClientReadyRequest) (*protos.ClientReadyResponse, error) {
	// Auto-select first system if none active
	systems := p.DevEnv.AvailableSystems()
	if p.DevEnv.ActiveSystem() == nil && len(systems) > 0 {
		if err := p.DevEnv.Use(systems[0]); err != nil {
			return nil, fmt.Errorf("failed to auto-select system: %w", err)
		}
	}

	return &protos.ClientReadyResponse{
		Success: true,
		Workspace: &protos.Workspace{
			Id:           "default",
			ActiveDesign: p.DevEnv.GetActiveSystemName(),
		},
	}, nil
}

func (p *WorkspacePresenter) FileSelected(ctx context.Context, req *protos.FileSelectedRequest) (*protos.FileSelectedResponse, error) {
	if err := p.DevEnv.LoadFile(req.FilePath); err != nil {
		return nil, fmt.Errorf("failed to load file: %w", err)
	}

	// Auto-select first system if none active
	systems := p.DevEnv.AvailableSystems()
	if p.DevEnv.ActiveSystem() == nil && len(systems) > 0 {
		p.DevEnv.Use(systems[0])
	}

	return &protos.FileSelectedResponse{}, nil
}

func (p *WorkspacePresenter) FileSaved(ctx context.Context, req *protos.FileSavedRequest) (*protos.FileSavedResponse, error) {
	if err := p.DevEnv.LoadFile(req.FilePath); err != nil {
		return nil, fmt.Errorf("failed to reload file: %w", err)
	}
	return &protos.FileSavedResponse{}, nil
}

func (p *WorkspacePresenter) UseSystem(ctx context.Context, req *protos.UseSystemRequest) (*protos.UseSystemResponse, error) {
	if err := p.DevEnv.Use(req.SystemName); err != nil {
		return nil, err
	}
	return &protos.UseSystemResponse{}, nil
}

func (p *WorkspacePresenter) AddGenerator(ctx context.Context, req *protos.AddGeneratorRequest) (*protos.AddGeneratorResponse, error) {
	gen := req.Generator
	if gen == nil {
		return nil, fmt.Errorf("generator is required")
	}

	genInfo := &runtime.Generator{GeneratorConfig: FromProtoGenerator(gen)}
	if err := p.DevEnv.AddGenerator(genInfo); err != nil {
		return nil, err
	}

	if req.ApplyFlows {
		p.DevEnv.EvaluateFlows("runtime")
	}

	return &protos.AddGeneratorResponse{Generator: gen}, nil
}

func (p *WorkspacePresenter) UpdateGenerator(ctx context.Context, req *protos.UpdateGeneratorRequest) (*protos.UpdateGeneratorResponse, error) {
	gen := req.Generator
	if gen == nil {
		return nil, fmt.Errorf("generator is required")
	}

	if err := p.DevEnv.UpdateGenerator(gen.Name, gen.Rate); err != nil {
		return nil, err
	}

	if req.ApplyFlows {
		p.DevEnv.EvaluateFlows("runtime")
	}

	return &protos.UpdateGeneratorResponse{Generator: gen}, nil
}

func (p *WorkspacePresenter) DeleteGenerator(ctx context.Context, req *protos.DeleteGeneratorRequest) (*protos.DeleteGeneratorResponse, error) {
	if err := p.DevEnv.RemoveGenerator(req.GeneratorName); err != nil {
		return nil, err
	}

	if req.ApplyFlows {
		p.DevEnv.EvaluateFlows("runtime")
	}

	return &protos.DeleteGeneratorResponse{}, nil
}

func (p *WorkspacePresenter) StartGenerator(ctx context.Context, req *protos.StartGeneratorRequest) (*protos.StartGeneratorResponse, error) {
	if err := p.DevEnv.StartGenerator(req.GeneratorName); err != nil {
		return nil, err
	}
	return &protos.StartGeneratorResponse{}, nil
}

func (p *WorkspacePresenter) StopGenerator(ctx context.Context, req *protos.StopGeneratorRequest) (*protos.StopGeneratorResponse, error) {
	if err := p.DevEnv.StopGenerator(req.GeneratorName); err != nil {
		return nil, err
	}
	return &protos.StopGeneratorResponse{}, nil
}

func (p *WorkspacePresenter) StartAllGenerators(ctx context.Context, req *protos.StartAllGeneratorsRequest) (*protos.StartAllGeneratorsResponse, error) {
	total, started, alreadyRunning, err := p.DevEnv.StartAllGenerators()
	if err != nil {
		return nil, err
	}
	return &protos.StartAllGeneratorsResponse{
		TotalGenerators:     int32(total),
		StartedCount:        int32(started),
		AlreadyRunningCount: int32(alreadyRunning),
	}, nil
}

func (p *WorkspacePresenter) StopAllGenerators(ctx context.Context, req *protos.StopAllGeneratorsRequest) (*protos.StopAllGeneratorsResponse, error) {
	total, stopped, alreadyStopped, err := p.DevEnv.StopAllGenerators()
	if err != nil {
		return nil, err
	}
	return &protos.StopAllGeneratorsResponse{
		TotalGenerators:     int32(total),
		StoppedCount:        int32(stopped),
		AlreadyStoppedCount: int32(alreadyStopped),
	}, nil
}

func (p *WorkspacePresenter) AddMetric(ctx context.Context, req *protos.AddMetricRequest) (*protos.AddMetricResponse, error) {
	m := req.Metric
	if m == nil {
		return nil, fmt.Errorf("metric is required")
	}

	spec := &runtime.Metric{MetricConfig: FromProtoMetric(m)}
	if err := p.DevEnv.AddMetric(spec); err != nil {
		return nil, RPCError(err)
	}

	return &protos.AddMetricResponse{Metric: m}, nil
}

func (p *WorkspacePresenter) DeleteMetric(ctx context.Context, req *protos.DeleteMetricRequest) (*protos.DeleteMetricResponse, error) {
	if err := p.DevEnv.RemoveMetric(req.MetricName); err != nil {
		return nil, err
	}
	return &protos.DeleteMetricResponse{}, nil
}

// defaultMetricPointsLimit caps a GetMetricPoints reply when the request sets no limit.
const defaultMetricPointsLimit = 300

// GetMetricPoints returns a metric's aggregated points newer than req.After, oldest first.
// Timestamps go out and come back as Unix seconds rounded to the millisecond, so a
// page that passes back the last timestamp it received never gets that point again.
// With more points than the limit, the newest are kept.
func (p *WorkspacePresenter) GetMetricPoints(ctx context.Context, req *protos.GetMetricPointsRequest) (*protos.GetMetricPointsResponse, error) {
	limit := int(req.Limit)
	if limit <= 0 {
		limit = defaultMetricPointsLimit
	}
	afterMs := int64(math.Round(req.After * 1000))
	result, err := p.DevEnv.QueryMetrics(req.MetricName, runtime.QueryOptions{
		StartTime: time.UnixMilli(afterMs + 1),
		EndTime:   time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC),
		Limit:     limit,
	})
	if err != nil {
		return nil, err
	}
	// The store returns newest first.
	resp := &protos.GetMetricPointsResponse{Points: make([]*protos.MetricPoint, len(result.Points))}
	for i, pt := range result.Points {
		resp.Points[len(result.Points)-1-i] = &protos.MetricPoint{
			Timestamp: float64(pt.Timestamp.UnixMilli()) / 1000,
			Value:     pt.Value,
		}
	}
	return resp, nil
}

func (p *WorkspacePresenter) SetParameter(ctx context.Context, req *protos.SetParameterRequest) (*protos.SetParameterResponse, error) {
	value := parseParameterValue(req.NewValue)
	if err := p.DevEnv.SetParameter(req.Path, value); err != nil {
		return nil, err
	}

	// Re-evaluate flows after parameter change
	p.DevEnv.EvaluateFlows("runtime")

	return &protos.SetParameterResponse{Success: true, NewValue: req.NewValue}, nil
}

func (p *WorkspacePresenter) EvaluateFlows(ctx context.Context, req *protos.EvaluateFlowsRequest) (*protos.EvaluateFlowsResponse, error) {
	strategy := req.Strategy
	if strategy == "" {
		strategy = "runtime"
	}

	result, err := p.DevEnv.EvaluateFlows(strategy)
	if err != nil {
		return nil, err
	}

	return &protos.EvaluateFlowsResponse{
		Strategy:       strategy,
		Status:         "applied",
		ComponentRates: result.Flows.ComponentRates,
	}, nil
}

func (p *WorkspacePresenter) DiagramComponentClicked(ctx context.Context, req *protos.DiagramComponentClickedRequest) (*protos.DiagramComponentClickedResponse, error) {
	// Highlighting is a browser-local concern; no WASM round-trip needed.
	return &protos.DiagramComponentClickedResponse{Success: true}, nil
}

func (p *WorkspacePresenter) DiagramComponentHovered(ctx context.Context, req *protos.DiagramComponentHoveredRequest) (*protos.DiagramComponentHoveredResponse, error) {
	return &protos.DiagramComponentHoveredResponse{Success: true}, nil
}

// ============================================================================
// Helpers
// ============================================================================

// parseParameterValue converts a string value to the most appropriate Go type.
func parseParameterValue(s string) any {
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return v
	}
	if v, err := strconv.ParseBool(s); err == nil {
		return v
	}
	return s
}

// systemNamesToInfos converts a list of system names to SystemInfo protos.
func systemNamesToInfos(names []string) []*protos.SystemInfo {
	infos := make([]*protos.SystemInfo, len(names))
	for i, name := range names {
		infos[i] = &protos.SystemInfo{Id: name, Name: name}
	}
	return infos
}

// WatchWorkspace streams the page's updates until the page closes the call
// (#53). The stream carries what DevEnv pushes to Events, in order.
func (p *WorkspacePresenter) WatchWorkspace(ctx context.Context, req *protos.WatchWorkspaceRequest, stream *connect.ServerStream[protos.WorkspaceEvent]) error {
	if p.Events == nil {
		return connect.NewError(connect.CodeUnimplemented, fmt.Errorf("this presenter has no event stream"))
	}
	return p.Events.Stream(ctx, stream.Send)
}
