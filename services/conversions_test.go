package services

import (
	"reflect"
	"testing"

	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/lib/runtime"
	"google.golang.org/protobuf/proto"
)

// requireAllFieldsSet fails when the fixture leaves an exported field at its
// zero value, so a field added to the proto later must be added to the
// fixture, and then to the conversion.
func requireAllFieldsSet(t *testing.T, msg any) {
	t.Helper()
	v := reflect.ValueOf(msg).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Type().Field(i)
		if f.IsExported() && v.Field(i).IsZero() {
			t.Fatalf("fixture leaves %s.%s unset", v.Type().Name(), f.Name)
		}
	}
}

func TestGeneratorProtoRoundTrip(t *testing.T) {
	in := &protos.Generator{Name: "baseline", Component: "arch.app", Method: "Shorten", Rate: 5, Duration: 30, Enabled: true}
	requireAllFieldsSet(t, in)
	if out := ToProtoGenerator(FromProtoGenerator(in)); !proto.Equal(in, out) {
		t.Errorf("round trip changed the generator:\n in: %v\nout: %v", in, out)
	}
}

func TestMetricProtoRoundTrip(t *testing.T) {
	in := &protos.Metric{
		Name: "latency", Component: "arch.app", Methods: []string{"Shorten", "Redirect"}, Enabled: true,
		MetricType: "latency", Aggregation: "p90", AggregationWindow: 1,
		MatchResult: "Ok", MatchResultType: "HttpStatusCode",
		OldestTimestamp: 1, NewestTimestamp: 2, NumDataPoints: 3,
	}
	requireAllFieldsSet(t, in)
	if out := ToProtoMetric(FromProtoMetric(in)); !proto.Equal(in, out) {
		t.Errorf("round trip changed the metric:\n in: %v\nout: %v", in, out)
	}
}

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
