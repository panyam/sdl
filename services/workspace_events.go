package services

import (
	"context"
	"sync"

	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
)

// maxQueuedEvents bounds the events kept while no page is watching. Past it the
// oldest are dropped, so a worker whose page went away doesn't grow forever.
const maxQueuedEvents = 1024

// WorkspaceEvents is a WorkspacePage that queues each update as a
// WorkspaceEvent for the page's WatchWorkspace stream (#53). Updates made
// before the page starts watching wait in the queue, so none are lost to that
// race. It serves one watcher at a time: two watchers would split the events.
type WorkspaceEvents struct {
	mu     sync.Mutex
	queue  []*protos.WorkspaceEvent
	notify chan struct{}
}

// NewWorkspaceEvents returns an empty event queue.
func NewWorkspaceEvents() *WorkspaceEvents {
	return &WorkspaceEvents{notify: make(chan struct{}, 1)}
}

func (e *WorkspaceEvents) push(ev *protos.WorkspaceEvent) {
	e.mu.Lock()
	if len(e.queue) >= maxQueuedEvents {
		e.queue = e.queue[1:]
	}
	e.queue = append(e.queue, ev)
	e.mu.Unlock()
	select {
	case e.notify <- struct{}{}:
	default:
	}
}

// Stream sends every queued event, then each new one as it is pushed, until ctx
// ends (returning nil) or send fails (returning its error).
func (e *WorkspaceEvents) Stream(ctx context.Context, send func(*protos.WorkspaceEvent) error) error {
	for {
		e.mu.Lock()
		batch := e.queue
		e.queue = nil
		e.mu.Unlock()
		for _, ev := range batch {
			if err := send(ev); err != nil {
				return err
			}
		}
		if len(batch) > 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-e.notify:
		}
	}
}

func (e *WorkspaceEvents) OnSystemChanged(systemName string, availableSystems []string) {
	e.push(&protos.WorkspaceEvent{Event: &protos.WorkspaceEvent_SystemChanged{SystemChanged: &protos.DevEnvSystemChangedRequest{
		SystemName: systemName, AvailableSystems: availableSystems,
	}}})
}

func (e *WorkspaceEvents) OnAvailableSystemsChanged(systemNames []string) {
	e.push(&protos.WorkspaceEvent{Event: &protos.WorkspaceEvent_AvailableSystemsChanged{AvailableSystemsChanged: &protos.DevEnvAvailableSystemsRequest{
		SystemNames: systemNames,
	}}})
}

func (e *WorkspaceEvents) UpdateDiagram(diagram *SystemDiagram) {
	e.push(&protos.WorkspaceEvent{Event: &protos.WorkspaceEvent_UpdateDiagram{UpdateDiagram: &protos.UpdateDiagramRequest{
		Diagram: ToProtoSystemDiagram(diagram),
	}}})
}

func (e *WorkspaceEvents) UpdateGenerator(name string, generator *protos.Generator) {
	e.push(&protos.WorkspaceEvent{Event: &protos.WorkspaceEvent_UpdateGenerator{UpdateGenerator: &protos.DevEnvUpdateGeneratorRequest{
		Name: name, Generator: generator,
	}}})
}

func (e *WorkspaceEvents) RemoveGenerator(name string) {
	e.push(&protos.WorkspaceEvent{Event: &protos.WorkspaceEvent_RemoveGenerator{RemoveGenerator: &protos.DevEnvRemoveGeneratorRequest{Name: name}}})
}

func (e *WorkspaceEvents) UpdateMetric(name string, metric *protos.Metric) {
	e.push(&protos.WorkspaceEvent{Event: &protos.WorkspaceEvent_UpdateMetric{UpdateMetric: &protos.DevEnvUpdateMetricRequest{
		Name: name, Metric: metric,
	}}})
}

func (e *WorkspaceEvents) RemoveMetric(name string) {
	e.push(&protos.WorkspaceEvent{Event: &protos.WorkspaceEvent_RemoveMetric{RemoveMetric: &protos.DevEnvRemoveMetricRequest{Name: name}}})
}

func (e *WorkspaceEvents) UpdateFlowRates(rates map[string]float64, strategy string) {
	e.push(&protos.WorkspaceEvent{Event: &protos.WorkspaceEvent_UpdateFlowRates{UpdateFlowRates: &protos.UpdateFlowRatesRequest{
		Rates: rates, Strategy: strategy,
	}}})
}

func (e *WorkspaceEvents) LogMessage(level string, message string, source string) {
	e.push(&protos.WorkspaceEvent{Event: &protos.WorkspaceEvent_LogMessage{LogMessage: &protos.LogMessageRequest{
		Level: level, Message: message, Source: source,
	}}})
}
