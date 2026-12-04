package devenvbe

import (
	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/lib/runtime"
)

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
