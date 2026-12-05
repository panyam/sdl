package core

import (
	"math"
	"math/rand"
	"testing"
)

func TestRangeDrawsStayInBoundsAndMatchTheMean(t *testing.T) {
	for _, c := range []struct {
		name string
		r    Range
	}{
		{"uniform", Range{Low: 0.008, High: 0.012}},
		{"triangle", Range{Low: 0.008, Mode: 0.009, High: 0.012, Triangular: true}},
		{"triangle at low", Range{Low: 1, Mode: 1, High: 4, Triangular: true}},
		{"int uniform", Range{Low: 1, High: 5, Integer: true}},
		{"int triangle", Range{Low: 1, Mode: 2, High: 9, Triangular: true, Integer: true}},
	} {
		rng := rand.New(rand.NewSource(1))
		const n = 20000
		sum := 0.0
		seen := map[float64]bool{}
		for range n {
			v := c.r.Sample(rng)
			if v < c.r.Low || v > c.r.High {
				t.Fatalf("%s: draw %v outside [%v, %v]", c.name, v, c.r.Low, c.r.High)
			}
			if c.r.Integer && v != math.Trunc(v) {
				t.Fatalf("%s: draw %v isn't whole", c.name, v)
			}
			sum += v
			seen[v] = true
		}
		mean := sum / n
		if tol := 0.02 * (c.r.High - c.r.Low); math.Abs(mean-c.r.Mean()) > tol {
			t.Errorf("%s: sample mean %v, Mean() %v", c.name, mean, c.r.Mean())
		}
		if c.name == "int uniform" {
			if len(seen) != 5 || !seen[1] || !seen[5] {
				t.Errorf("int uniform drew %v, want each of 1 to 5", seen)
			}
		} else if len(seen) < 5 {
			t.Errorf("%s: only %d distinct draws", c.name, len(seen))
		}
	}
}

func TestRangeQuantile(t *testing.T) {
	u := Range{Low: 10, High: 20}
	tri := Range{Low: 0, Mode: 5, High: 10, Triangular: true}
	iu := Range{Low: 1, High: 5, Integer: true}
	for _, c := range []struct {
		name    string
		r       Range
		p, want float64
	}{
		{"uniform low", u, 0, 10}, {"uniform median", u, 0.5, 15}, {"uniform p90", u, 0.9, 19},
		{"triangle low", tri, 0, 0}, {"triangle median", tri, 0.5, 5}, {"triangle p87.5", tri, 0.875, 7.5},
		{"int uniform low", iu, 0, 1}, {"int uniform mid", iu, 0.5, 3}, {"int uniform top", iu, 0.999, 5},
	} {
		if got := c.r.Quantile(c.p); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: Quantile(%v) = %v, want %v", c.name, c.p, got, c.want)
		}
	}
}

func TestPointRangeLeavesTheRandomSourceAlone(t *testing.T) {
	a, b := rand.New(rand.NewSource(7)), rand.New(rand.NewSource(7))
	if got := (Range{Low: 3, High: 3}).Sample(a); got != 3 {
		t.Fatalf("3 .. 3 drew %v", got)
	}
	if a.Float64() != b.Float64() {
		t.Error("sampling 3 .. 3 took a number from the random source")
	}
}
