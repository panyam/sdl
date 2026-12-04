package services

import (
	"github.com/panyam/sdl/gen/go/sdl/v1/plain"
	"github.com/panyam/sdl/lib/runtime"
)

// SystemDiagram conversions - kept because diagram types are built dynamically
// from runtime state and need conversion to proto for transport

func ToPlainSystemDiagram(d *SystemDiagram) *plain.SystemDiagram {
	if d == nil {
		return nil
	}

	nodes := make([]*plain.DiagramNode, len(d.Nodes))
	for i, n := range d.Nodes {
		nodes[i] = ToPlainDiagramNode(n)
	}

	edges := make([]*plain.DiagramEdge, len(d.Edges))
	for i, e := range d.Edges {
		edges[i] = ToPlainDiagramEdge(e)
	}

	return &plain.SystemDiagram{
		SystemName: d.SystemName,
		Nodes:      nodes,
		Edges:      edges,
	}
}

func ToPlainDiagramNode(n DiagramNode) *plain.DiagramNode {
	methods := make([]*plain.MethodInfo, len(n.Methods))
	for i, m := range n.Methods {
		methods[i] = &plain.MethodInfo{
			Name:       m.Name,
			ReturnType: m.ReturnType,
			Traffic:    m.Traffic,
		}
	}

	return &plain.DiagramNode{
		Id:       n.ID,
		Name:     n.Name,
		Type:     n.Type,
		Methods:  methods,
		Traffic:  n.Traffic,
		FullPath: n.FullPath,
		Icon:     n.Icon,
	}
}

func ToPlainDiagramEdge(e DiagramEdge) *plain.DiagramEdge {
	return &plain.DiagramEdge{
		FromId:      e.FromID,
		ToId:        e.ToID,
		FromMethod:  e.FromMethod,
		ToMethod:    e.ToMethod,
		Label:       e.Label,
		Order:       e.Order,
		Condition:   e.Condition,
		Probability: e.Probability,
		GeneratorId: e.GeneratorID,
		Color:       e.Color,
	}
}

// ToPlainGenerator copies a generator's config to the wire type. The result
// is a snapshot: later changes to g don't show in it.
func ToPlainGenerator(g *runtime.GeneratorConfig) *plain.Generator {
	return &plain.Generator{
		Name:      g.Name,
		Component: g.Component,
		Method:    g.Method,
		Rate:      g.Rate,
		Duration:  g.Duration,
		Enabled:   g.Enabled,
	}
}

// FromPlainGenerator copies a wire generator into a new runtime config.
func FromPlainGenerator(g *plain.Generator) *runtime.GeneratorConfig {
	return &runtime.GeneratorConfig{
		Name:      g.Name,
		Component: g.Component,
		Method:    g.Method,
		Rate:      g.Rate,
		Duration:  g.Duration,
		Enabled:   g.Enabled,
	}
}

// ToPlainMetric copies a metric's config, and its stats when it came from
// MetricTracer.ListMetrics, to the wire type. The result is a snapshot.
func ToPlainMetric(m *runtime.MetricConfig) *plain.Metric {
	return &plain.Metric{
		Name:              m.Name,
		Component:         m.Component,
		Methods:           m.Methods,
		Enabled:           m.Enabled,
		MetricType:        m.MetricType,
		Aggregation:       m.Aggregation,
		AggregationWindow: m.AggregationWindow,
		MatchResult:       m.MatchResult,
		MatchResultType:   m.MatchResultType,
		OldestTimestamp:   m.OldestTimestamp,
		NewestTimestamp:   m.NewestTimestamp,
		NumDataPoints:     m.NumDataPoints,
	}
}

// FromPlainMetric copies a wire metric into a new runtime config.
func FromPlainMetric(m *plain.Metric) *runtime.MetricConfig {
	return &runtime.MetricConfig{
		Name:              m.Name,
		Component:         m.Component,
		Methods:           m.Methods,
		Enabled:           m.Enabled,
		MetricType:        m.MetricType,
		Aggregation:       m.Aggregation,
		AggregationWindow: m.AggregationWindow,
		MatchResult:       m.MatchResult,
		MatchResultType:   m.MatchResultType,
		OldestTimestamp:   m.OldestTimestamp,
		NewestTimestamp:   m.NewestTimestamp,
		NumDataPoints:     m.NumDataPoints,
	}
}
