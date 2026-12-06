package core

import (
	"math"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

func TestLogNormalDrawsStayInBoundsAndMatchTheMean(t *testing.T) {
	for _, c := range []struct {
		name string
		r    Range
	}{
		{"wide bounds", Range{Low: 0.005, High: 0.5, Family: LogNormal, Args: []float64{0.020, 0.120}}},
		{"low bound cuts the body", Range{Low: 0.015, High: 0.5, Family: LogNormal, Args: []float64{0.020, 0.120}}},
		{"high bound at p99", Range{Low: 0, High: 0.120, Family: LogNormal, Args: []float64{0.020, 0.120}}},
	} {
		rng := rand.New(rand.NewSource(1))
		const n = 50000
		sum := 0.0
		for range n {
			v := c.r.Sample(rng)
			if v < c.r.Low || v > c.r.High {
				t.Fatalf("%s: draw %v outside [%v, %v]", c.name, v, c.r.Low, c.r.High)
			}
			sum += v
		}
		mean := c.r.Mean()
		if got := sum / n; math.Abs(got-mean)/mean > 0.02 {
			t.Errorf("%s: sample mean %v, Mean() %v", c.name, got, mean)
		}
		// Mean() is the closed form; a midpoint sum over Quantile is the same
		// integral done numerically.
		const k = 100000
		numeric := 0.0
		for i := range k {
			numeric += c.r.Quantile((float64(i) + 0.5) / k)
		}
		if numeric /= k; math.Abs(numeric-mean)/mean > 1e-3 {
			t.Errorf("%s: Mean() %v, integral of Quantile %v", c.name, mean, numeric)
		}
	}
}

// The arguments describe the curve before the cut, so bounds well outside its
// body leave the median and p99 close to them (#202's "Done when").
func TestLogNormalMedianAndP99(t *testing.T) {
	r := Range{Low: 0.005, High: 0.5, Family: LogNormal, Args: []float64{0.020, 0.120}}
	rng := rand.New(rand.NewSource(1))
	draws := make([]float64, 100000)
	for i := range draws {
		draws[i] = r.Sample(rng)
	}
	sort.Float64s(draws)
	p50, p99 := draws[len(draws)/2], draws[len(draws)*99/100]
	if math.Abs(p50-0.0207) > 0.0005 {
		t.Errorf("p50 = %v, want about 0.0207", p50)
	}
	if math.Abs(p99-0.1212) > 0.004 {
		t.Errorf("p99 = %v, want about 0.1212", p99)
	}
	if q := r.Quantile(0.5); math.Abs(q-0.02071) > 0.00002 {
		t.Errorf("Quantile(0.5) = %v, want about 0.02071", q)
	}
}

func TestLogNormalCheck(t *testing.T) {
	for _, c := range []struct {
		low, high, median, p99 float64
		want                   string
	}{
		{0.005, 0.5, 0.020, 0.120, ""},
		{0.005, 0.5, 0, 0.120, "must be above 0"},
		{0.030, 0.5, 0.020, 0.120, "low <= median < p99 <= high"},
		{0.005, 0.1, 0.020, 0.120, "low <= median < p99 <= high"},
		{0.005, 0.5, 0.120, 0.120, "low <= median < p99 <= high"},
		{0.005, 0.5, 0.120, 0.020, "low <= median < p99 <= high"},
	} {
		err := LogNormal.Check(c.low, c.high, []float64{c.median, c.p99})
		if c.want == "" {
			if err != nil {
				t.Errorf("%v: unexpected error %v", c, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: got %v, want %q", c, err, c.want)
		}
	}
}

func TestFamilyRangeTakesOneDrawPerSample(t *testing.T) {
	r := Range{Low: 0.005, High: 0.5, Family: LogNormal, Args: []float64{0.020, 0.120}}
	a, b := rand.New(rand.NewSource(7)), rand.New(rand.NewSource(7))
	r.Sample(a)
	b.Float64()
	if a.Float64() != b.Float64() {
		t.Fatal("a lognormal draw took more than one number from the RNG")
	}
}
