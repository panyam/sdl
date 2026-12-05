package services

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/panyam/sdl/gen/go/sdl/v1/plain"
	"github.com/panyam/sdl/lib/decl"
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

func (p *WorkspacePresenter) Initialize(ctx context.Context, req *plain.InitializePresenterRequest) (*plain.InitializePresenterResponse, error) {
	p.initialized = true
	return &plain.InitializePresenterResponse{
		Success:          true,
		WorkspaceId:      "default",
		AvailableSystems: systemNamesToInfos(p.DevEnv.AvailableSystems()),
	}, nil
}

func (p *WorkspacePresenter) ClientReady(ctx context.Context, req *plain.ClientReadyRequest) (*plain.ClientReadyResponse, error) {
	// Auto-select first system if none active
	systems := p.DevEnv.AvailableSystems()
	if p.DevEnv.ActiveSystem() == nil && len(systems) > 0 {
		if err := p.DevEnv.Use(systems[0]); err != nil {
			return nil, fmt.Errorf("failed to auto-select system: %w", err)
		}
	}

	return &plain.ClientReadyResponse{
		Success: true,
		Workspace: &plain.Workspace{
			Id:           "default",
			ActiveDesign: p.DevEnv.GetActiveSystemName(),
		},
	}, nil
}

func (p *WorkspacePresenter) FileSelected(ctx context.Context, req *plain.FileSelectedRequest) (*plain.FileSelectedResponse, error) {
	if err := p.DevEnv.LoadFile(req.FilePath); err != nil {
		return nil, fmt.Errorf("failed to load file: %w", err)
	}

	// Auto-select first system if none active
	systems := p.DevEnv.AvailableSystems()
	if p.DevEnv.ActiveSystem() == nil && len(systems) > 0 {
		p.DevEnv.Use(systems[0])
	}

	return &plain.FileSelectedResponse{}, nil
}

func (p *WorkspacePresenter) FileSaved(ctx context.Context, req *plain.FileSavedRequest) (*plain.FileSavedResponse, error) {
	if err := p.DevEnv.LoadFile(req.FilePath); err != nil {
		return nil, fmt.Errorf("failed to reload file: %w", err)
	}
	return &plain.FileSavedResponse{}, nil
}

// ValidateFile returns the errors in an edited buffer, in line order, for
// the editor's markers. It saves nothing and leaves the active system alone.
func (p *WorkspacePresenter) ValidateFile(ctx context.Context, req *plain.ValidateFileRequest) (*plain.ValidateFileResponse, error) {
	resp := &plain.ValidateFileResponse{}
	for _, err := range p.DevEnv.ValidateFile(req.FilePath, req.Content) {
		resp.Diagnostics = append(resp.Diagnostics, diagnostic(req.FilePath, err))
	}
	slices.SortStableFunc(resp.Diagnostics, func(a, b *plain.Diagnostic) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
	return resp, nil
}

// diagnostic places err in path. An error with no position in path goes on
// line 1, with its full text.
func diagnostic(path string, err error) *plain.Diagnostic {
	var se *decl.SourceError
	if errors.As(err, &se) && se.File == path && se.Pos.Line > 0 {
		return &plain.Diagnostic{Line: int32(se.Pos.Line), Column: int32(max(se.Pos.Col, 1)), Message: se.Msg}
	}
	return &plain.Diagnostic{Line: 1, Column: 1, Message: err.Error()}
}

func (p *WorkspacePresenter) UseSystem(ctx context.Context, req *plain.UseSystemRequest) (*plain.UseSystemResponse, error) {
	if err := p.DevEnv.Use(req.SystemName); err != nil {
		return nil, err
	}
	return &plain.UseSystemResponse{}, nil
}

func (p *WorkspacePresenter) AddGenerator(ctx context.Context, req *plain.AddGeneratorRequest) (*plain.AddGeneratorResponse, error) {
	gen := req.Generator
	if gen == nil {
		return nil, fmt.Errorf("generator is required")
	}

	genInfo := &runtime.Generator{GeneratorConfig: FromPlainGenerator(gen)}
	if err := p.DevEnv.AddGenerator(genInfo); err != nil {
		return nil, err
	}

	if req.ApplyFlows {
		p.DevEnv.EvaluateFlows("runtime")
	}

	return &plain.AddGeneratorResponse{Generator: gen}, nil
}

func (p *WorkspacePresenter) UpdateGenerator(ctx context.Context, req *plain.UpdateGeneratorRequest) (*plain.UpdateGeneratorResponse, error) {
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

	return &plain.UpdateGeneratorResponse{Generator: gen}, nil
}

func (p *WorkspacePresenter) DeleteGenerator(ctx context.Context, req *plain.DeleteGeneratorRequest) (*plain.DeleteGeneratorResponse, error) {
	if err := p.DevEnv.RemoveGenerator(req.GeneratorName); err != nil {
		return nil, err
	}

	if req.ApplyFlows {
		p.DevEnv.EvaluateFlows("runtime")
	}

	return &plain.DeleteGeneratorResponse{}, nil
}

func (p *WorkspacePresenter) StartGenerator(ctx context.Context, req *plain.StartGeneratorRequest) (*plain.StartGeneratorResponse, error) {
	if err := p.DevEnv.StartGenerator(req.GeneratorName); err != nil {
		return nil, err
	}
	return &plain.StartGeneratorResponse{}, nil
}

func (p *WorkspacePresenter) StopGenerator(ctx context.Context, req *plain.StopGeneratorRequest) (*plain.StopGeneratorResponse, error) {
	if err := p.DevEnv.StopGenerator(req.GeneratorName); err != nil {
		return nil, err
	}
	return &plain.StopGeneratorResponse{}, nil
}

func (p *WorkspacePresenter) StartAllGenerators(ctx context.Context, req *plain.StartAllGeneratorsRequest) (*plain.StartAllGeneratorsResponse, error) {
	total, started, alreadyRunning, err := p.DevEnv.StartAllGenerators()
	if err != nil {
		return nil, err
	}
	return &plain.StartAllGeneratorsResponse{
		TotalGenerators:     int32(total),
		StartedCount:        int32(started),
		AlreadyRunningCount: int32(alreadyRunning),
	}, nil
}

func (p *WorkspacePresenter) StopAllGenerators(ctx context.Context, req *plain.StopAllGeneratorsRequest) (*plain.StopAllGeneratorsResponse, error) {
	total, stopped, alreadyStopped, err := p.DevEnv.StopAllGenerators()
	if err != nil {
		return nil, err
	}
	return &plain.StopAllGeneratorsResponse{
		TotalGenerators:     int32(total),
		StoppedCount:        int32(stopped),
		AlreadyStoppedCount: int32(alreadyStopped),
	}, nil
}

func (p *WorkspacePresenter) AddMetric(ctx context.Context, req *plain.AddMetricRequest) (*plain.AddMetricResponse, error) {
	m := req.Metric
	if m == nil {
		return nil, fmt.Errorf("metric is required")
	}

	spec := &runtime.Metric{MetricConfig: FromPlainMetric(m)}
	if err := p.DevEnv.AddMetric(spec); err != nil {
		return nil, err
	}

	return &plain.AddMetricResponse{Metric: m}, nil
}

func (p *WorkspacePresenter) DeleteMetric(ctx context.Context, req *plain.DeleteMetricRequest) (*plain.DeleteMetricResponse, error) {
	if err := p.DevEnv.RemoveMetric(req.MetricName); err != nil {
		return nil, err
	}
	return &plain.DeleteMetricResponse{}, nil
}

// defaultMetricPointsLimit caps a GetMetricPoints reply when the request sets no limit.
const defaultMetricPointsLimit = 300

// GetMetricPoints returns a metric's aggregated points newer than req.After, oldest first.
// Timestamps go out and come back as Unix seconds rounded to the millisecond, so a
// page that passes back the last timestamp it received never gets that point again.
// With more points than the limit, the newest are kept.
func (p *WorkspacePresenter) GetMetricPoints(ctx context.Context, req *plain.GetMetricPointsRequest) (*plain.GetMetricPointsResponse, error) {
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
	resp := &plain.GetMetricPointsResponse{Points: make([]*plain.MetricPoint, len(result.Points))}
	for i, pt := range result.Points {
		resp.Points[len(result.Points)-1-i] = &plain.MetricPoint{
			Timestamp: float64(pt.Timestamp.UnixMilli()) / 1000,
			Value:     pt.Value,
		}
	}
	return resp, nil
}

func (p *WorkspacePresenter) SetParameter(ctx context.Context, req *plain.SetParameterRequest) (*plain.SetParameterResponse, error) {
	value := parseParameterValue(req.NewValue)
	if err := p.DevEnv.SetParameter(req.Path, value); err != nil {
		return nil, err
	}

	// Re-evaluate flows after parameter change
	p.DevEnv.EvaluateFlows("runtime")

	return &plain.SetParameterResponse{Success: true, NewValue: req.NewValue}, nil
}

func (p *WorkspacePresenter) EvaluateFlows(ctx context.Context, req *plain.EvaluateFlowsRequest) (*plain.EvaluateFlowsResponse, error) {
	strategy := req.Strategy
	if strategy == "" {
		strategy = "runtime"
	}

	result, err := p.DevEnv.EvaluateFlows(strategy)
	if err != nil {
		return nil, err
	}

	return &plain.EvaluateFlowsResponse{
		Strategy:       strategy,
		Status:         "applied",
		ComponentRates: result.Flows.ComponentRates,
	}, nil
}

func (p *WorkspacePresenter) DiagramComponentClicked(ctx context.Context, req *plain.DiagramComponentClickedRequest) (*plain.DiagramComponentClickedResponse, error) {
	// Highlighting is a browser-local concern; no WASM round-trip needed.
	return &plain.DiagramComponentClickedResponse{Success: true}, nil
}

func (p *WorkspacePresenter) DiagramComponentHovered(ctx context.Context, req *plain.DiagramComponentHoveredRequest) (*plain.DiagramComponentHoveredResponse, error) {
	return &plain.DiagramComponentHoveredResponse{Success: true}, nil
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

// systemNamesToInfos converts a list of system names to SystemInfo plain.
func systemNamesToInfos(names []string) []*plain.SystemInfo {
	infos := make([]*plain.SystemInfo, len(names))
	for i, name := range names {
		infos[i] = &plain.SystemInfo{Id: name, Name: name}
	}
	return infos
}

// WatchWorkspace streams the page's updates until the page closes the call
// (#53). The stream carries what DevEnv pushes to Events, in order.
func (p *WorkspacePresenter) WatchWorkspace(ctx context.Context, req *plain.WatchWorkspaceRequest, send func(*plain.WorkspaceEvent) error) error {
	if p.Events == nil {
		return ErrNoEventStream
	}
	return p.Events.Stream(ctx, send)
}
