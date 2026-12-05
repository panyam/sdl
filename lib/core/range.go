package core

import (
	"fmt"
	"math"
	"math/rand"
)

// Range is a bounded numeric distribution, built from SDL's `low .. high`
// (uniform) or `low .. mode .. high` (triangular) (#201). Every draw lies in
// [Low, High]. Callers check Low <= Mode <= High before building one.
//
// A Range with Integer set draws whole numbers: uniform over Low..High with
// both ends included, and a triangle rounded to the nearest whole number.
type Range struct {
	Low, Mode, High float64
	Triangular      bool
	Integer         bool
}

func (r *Range) String() string {
	if r.Triangular {
		return fmt.Sprintf("%v .. %v .. %v", r.Low, r.Mode, r.High)
	}
	return fmt.Sprintf("%v .. %v", r.Low, r.High)
}

// Sample draws one value as Quantile of a uniform number from rng, so each
// draw takes exactly one number from rng. A range with Low == High returns
// Low without touching rng, so `V .. V` doesn't shift later draws.
func (r Range) Sample(rng *rand.Rand) float64 {
	if r.Low == r.High {
		return r.Low
	}
	return r.Quantile(rng.Float64())
}

// Mean is the distribution's expected value. Flow analysis reads it in place
// of drawing (#201).
func (r Range) Mean() float64 {
	if r.Triangular {
		return (r.Low + r.Mode + r.High) / 3
	}
	return (r.Low + r.High) / 2
}

// Quantile is the inverse CDF: the value below which a share p of draws fall,
// for p in [0, 1). An analytical evaluator can use it to split a range into
// buckets (designs/JITTER.md, D8).
func (r Range) Quantile(p float64) float64 {
	p = math.Max(0, math.Min(p, 1))
	if r.Low == r.High {
		return r.Low
	}
	if r.Integer && !r.Triangular {
		n := r.High - r.Low + 1
		return math.Min(r.Low+math.Floor(p*n), r.High)
	}
	var q float64
	if r.Triangular {
		width := r.High - r.Low
		split := (r.Mode - r.Low) / width
		if p < split {
			q = r.Low + math.Sqrt(p*width*(r.Mode-r.Low))
		} else {
			q = r.High - math.Sqrt((1-p)*width*(r.High-r.Mode))
		}
	} else {
		// The conversion rounds the product, so arm64 doesn't fuse it into a
		// multiply-add and draw different last digits than amd64.
		q = r.Low + float64(p*(r.High-r.Low))
	}
	if r.Integer {
		q = math.Round(q)
	}
	return q
}
