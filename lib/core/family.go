package core

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Family is a named distribution a range draws from with `low .. high using
// name(args)` (#202). Inference and the runtime share the Families table, so a
// new family is one entry here plus its test.
//
// Every family is cut off at the range's bounds: draws outside [low, high] are
// dropped and the rest of the curve is rescaled to fill the range. So a family's
// arguments describe the curve before the cut, and the range's own median and
// p99 drift from them when a bound cuts into the body of the curve.
type Family struct {
	Name string
	// Params names each argument, in order, for error messages.
	Params []string
	// Check reports why args can't describe this family inside [low, high],
	// or nil. Inference calls it on constant arguments and the runtime on
	// computed ones.
	Check func(low, high float64, args []float64) error
	// CDF and Quantile describe the uncut curve. Quantile takes p in (0, 1).
	CDF      func(x float64, args []float64) float64
	Quantile func(p float64, args []float64) float64
	// PartialMean is the integral of x times the uncut density from -inf to x.
	PartialMean func(x float64, args []float64) float64
}

// Families lists the families `using` accepts, by name.
var Families = map[string]*Family{
	"lognormal": LogNormal,
}

// FamilyNames lists the known family names in order, for error messages.
func FamilyNames() string {
	names := make([]string, 0, len(Families))
	for n := range Families {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// z99 is the standard normal's 0.99 quantile.
const z99 = 2.3263478740408408

func stdNormalCDF(x float64) float64 { return 0.5 * math.Erfc(-x/math.Sqrt2) }

func stdNormalQuantile(p float64) float64 { return math.Sqrt2 * math.Erfinv(2*p-1) }

// logNormalShape gives mu and sigma for a log-normal with the given median and
// p99. Check keeps sigma above 0.
func logNormalShape(args []float64) (mu, sigma float64) {
	mu = math.Log(args[0])
	return mu, (math.Log(args[1]) - mu) / z99
}

// LogNormal is `lognormal(median, p99)`: a log-normal curve whose median and
// 99th percentile, before the cut, are the two arguments. Both can be read
// off a latency chart.
var LogNormal = &Family{
	Name:   "lognormal",
	Params: []string{"median", "p99"},
	Check: func(low, high float64, args []float64) error {
		median, p99 := args[0], args[1]
		if median <= 0 {
			return fmt.Errorf("lognormal median %v must be above 0", median)
		}
		if !(low <= median && median < p99 && p99 <= high) {
			return fmt.Errorf("lognormal needs low <= median < p99 <= high, got %v, %v, %v, %v", low, median, p99, high)
		}
		return nil
	},
	CDF: func(x float64, args []float64) float64 {
		if x <= 0 {
			return 0
		}
		mu, sigma := logNormalShape(args)
		return stdNormalCDF((math.Log(x) - mu) / sigma)
	},
	Quantile: func(p float64, args []float64) float64 {
		mu, sigma := logNormalShape(args)
		return math.Exp(mu + float64(sigma*stdNormalQuantile(p)))
	},
	PartialMean: func(x float64, args []float64) float64 {
		if x <= 0 {
			return 0
		}
		mu, sigma := logNormalShape(args)
		return math.Exp(mu+float64(sigma*sigma)/2) * stdNormalCDF((math.Log(x)-mu-float64(sigma*sigma))/sigma)
	},
}
