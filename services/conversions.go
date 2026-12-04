package services

import (
	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/lib/runtime"
)

// SystemDiagram conversions - kept because diagram types are built dynamically
// from runtime state and need conversion to proto for transport

func ToProtoSystemDiagram(d *SystemDiagram) *protos.SystemDiagram {
	if d == nil {
		return nil
	}

	nodes := make([]*protos.DiagramNode, len(d.Nodes))
	for i, n := range d.Nodes {
		nodes[i] = ToProtoDiagramNode(n)
	}

	edges := make([]*protos.DiagramEdge, len(d.Edges))
	for i, e := range d.Edges {
		edges[i] = ToProtoDiagramEdge(e)
	}

	return &protos.SystemDiagram{
		SystemName: d.SystemName,
		Nodes:      nodes,
		Edges:      edges,
	}
}

func ToProtoDiagramNode(n DiagramNode) *protos.DiagramNode {
	methods := make([]*protos.MethodInfo, len(n.Methods))
	for i, m := range n.Methods {
		methods[i] = &protos.MethodInfo{
			Name:       m.Name,
			ReturnType: m.ReturnType,
			Traffic:    m.Traffic,
		}
	}

	return &protos.DiagramNode{
		Id:       n.ID,
		Name:     n.Name,
		Type:     n.Type,
		Methods:  methods,
		Traffic:  n.Traffic,
		FullPath: n.FullPath,
		Icon:     n.Icon,
	}
}

func ToProtoDiagramEdge(e DiagramEdge) *protos.DiagramEdge {
	return &protos.DiagramEdge{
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

// ToProtoGenerator copies a generator's config to the wire type. The result
// is a snapshot: later changes to g don't show in it.
func ToProtoGenerator(g *runtime.GeneratorConfig) *protos.Generator {
	return &protos.Generator{
		Name:      g.Name,
		Component: g.Component,
		Method:    g.Method,
		Rate:      g.Rate,
		Duration:  g.Duration,
		Enabled:   g.Enabled,
	}
}

// FromProtoGenerator copies a wire generator into a new runtime config.
func FromProtoGenerator(g *protos.Generator) *runtime.GeneratorConfig {
	return &runtime.GeneratorConfig{
		Name:      g.Name,
		Component: g.Component,
		Method:    g.Method,
		Rate:      g.Rate,
		Duration:  g.Duration,
		Enabled:   g.Enabled,
	}
}

// ToProtoMetric copies a metric's config, and its stats when it came from
// MetricTracer.ListMetrics, to the wire type. The result is a snapshot.
func ToProtoMetric(m *runtime.MetricConfig) *protos.Metric {
	return &protos.Metric{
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

// FromProtoMetric copies a wire metric into a new runtime config.
func FromProtoMetric(m *protos.Metric) *runtime.MetricConfig {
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

// ToProtoAllPathsTraceData converts a path trace to the wire type; nil gives nil.
func ToProtoAllPathsTraceData(d *runtime.AllPathsTraceData) *protos.AllPathsTraceData {
	if d == nil {
		return nil
	}
	return &protos.AllPathsTraceData{
		TraceId: d.TraceID,
		Root:    toProtoTraceNode(d.Root),
	}
}

func toProtoTraceNode(n runtime.TraceNode) *protos.TraceNode {
	pn := &protos.TraceNode{StartingTarget: n.StartingTarget}
	for _, e := range n.Edges {
		pn.Edges = append(pn.Edges, &protos.Edge{
			Id:            e.ID,
			NextNode:      toProtoTraceNode(e.NextNode),
			Label:         e.Label,
			IsAsync:       e.IsAsync,
			IsReverse:     e.IsReverse,
			Probability:   e.Probability,
			Condition:     e.Condition,
			IsConditional: e.IsConditional,
		})
	}
	for _, g := range n.Groups {
		pn.Groups = append(pn.Groups, &protos.GroupInfo{
			GroupStart: g.GroupStart,
			GroupEnd:   g.GroupEnd,
			GroupLabel: g.GroupLabel,
			GroupType:  g.GroupType,
		})
	}
	return pn
}
