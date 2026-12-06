package core

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
)

// Range is a bounded numeric distribution, built from SDL's `low .. high`
// (uniform), `low .. mode .. high` (triangular) (#201), or `low .. high using
// name(args)`, which sets Family and Args (#202). Every draw lies in
// [Low, High]. Callers check Low <= Mode <= High, and Family.Check, before
// building one.
//
// A Range with Integer set draws whole numbers: uniform over Low..High with
// both ends included, and a triangle rounded to the nearest whole number.
type Range struct {
	Low, Mode, High float64
	Triangular      bool
	Integer         bool
	Family          *Family
	Args            []float64
}

func (r *Range) String() string {
	if r.Family != nil {
		args := make([]string, len(r.Args))
		for i, a := range r.Args {
			args[i] = fmt.Sprint(a)
		}
		return fmt.Sprintf("%v .. %v using %s(%s)", r.Low, r.High, r.Family.Name, strings.Join(args, ", "))
	}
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
	if r.Family != nil && r.Low != r.High {
		f := r.Family
		kept := f.CDF(r.High, r.Args) - f.CDF(r.Low, r.Args)
		return (f.PartialMean(r.High, r.Args) - f.PartialMean(r.Low, r.Args)) / kept
	}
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
	if r.Family != nil {
		q = r.familyQuantile(p)
	} else if r.Triangular {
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

// familyQuantile maps p into the share of the family's curve between the
// bounds, so the cut-off curve still takes one uniform number per draw.
func (r Range) familyQuantile(p float64) float64 {
	f := r.Family
	lo, hi := f.CDF(r.Low, r.Args), f.CDF(r.High, r.Args)
	u := lo + float64(p*(hi-lo))
	if u <= 0 {
		return r.Low
	}
	if u >= 1 {
		return r.High
	}
	return math.Max(r.Low, math.Min(f.Quantile(u, r.Args), r.High))
}
