package devenvbe

import (
	"testing"

	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/lib/runtime"
	"google.golang.org/protobuf/proto"
)

func TestTraceDataToProto(t *testing.T) {
	data := &runtime.AllPathsTraceData{
		TraceID: "t1",
		Root: runtime.TraceNode{
			StartingTarget: "app.Shorten",
			Edges: []runtime.Edge{{
				ID: "1", Label: "db.Insert", IsAsync: true, IsReverse: true,
				Probability: "0.5", Condition: "x", IsConditional: true,
				NextNode: runtime.TraceNode{StartingTarget: "db.Insert"},
			}},
			Groups: []runtime.GroupInfo{{GroupStart: 0, GroupEnd: 1, GroupLabel: "retry", GroupType: "loop"}},
		},
	}
	got := ToProtoAllPathsTraceData(data)
	want := &protos.AllPathsTraceData{
		TraceId: "t1",
		Root: &protos.TraceNode{
			StartingTarget: "app.Shorten",
			Edges: []*protos.Edge{{
				Id: "1", Label: "db.Insert", IsAsync: true, IsReverse: true,
				Probability: "0.5", Condition: "x", IsConditional: true,
				NextNode: &protos.TraceNode{StartingTarget: "db.Insert"},
			}},
			Groups: []*protos.GroupInfo{{GroupStart: 0, GroupEnd: 1, GroupLabel: "retry", GroupType: "loop"}},
		},
	}
	if !proto.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if ToProtoAllPathsTraceData(nil) != nil {
		t.Error("nil trace data should convert to nil")
	}
}
