package services

import (
	"reflect"
	"testing"

	"github.com/panyam/sdl/gen/go/sdl/v1/plain"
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
	in := &plain.Generator{Name: "baseline", Component: "arch.app", Method: "Shorten", Rate: 5, Duration: 30, Enabled: true}
	requireAllFieldsSet(t, in)
	if out := ToPlainGenerator(FromPlainGenerator(in)); !reflect.DeepEqual(in, out) {
		t.Errorf("round trip changed the generator:\n in: %v\nout: %v", in, out)
	}
}

func TestMetricProtoRoundTrip(t *testing.T) {
	in := &plain.Metric{
		Name: "latency", Component: "arch.app", Methods: []string{"Shorten", "Redirect"}, Enabled: true,
		MetricType: "latency", Aggregation: "p90", AggregationWindow: 1,
		MatchResult: "Ok", MatchResultType: "HttpStatusCode",
		OldestTimestamp: 1, NewestTimestamp: 2, NumDataPoints: 3,
	}
	requireAllFieldsSet(t, in)
	if out := ToPlainMetric(FromPlainMetric(in)); !reflect.DeepEqual(in, out) {
		t.Errorf("round trip changed the metric:\n in: %v\nout: %v", in, out)
	}
}
