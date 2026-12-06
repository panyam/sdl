package runtime

import (
	"math"
	"math/rand"
	"sort"

	"github.com/panyam/sdl/lib/core"
)

// batchCDF is an iteration's latency CDF at the summary's distinct
// latencies. all[i] is the chance an iteration takes at most times[i], and
// ok[i] the chance it also succeeds, and fail[i] the chance it fails. pOK is
// the chance it succeeds at all.
//
// A batch of n iterations is sampled in one draw from the order statistics
// of n independent draws from this CDF (#221).
type batchCDF struct {
	times         []float64
	all, ok, fail []float64
	pOK           float64
}

// powN is x^n for a probability x, through logs so a large n neither
// overflows nor loses x's last digits.
func powN(x float64, n float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	return math.Exp(n * math.Log(x))
}

// rootN is u^(1/n): the probability the largest of n uniform draws falls
// below when its CDF is u.
func rootN(u float64, n float64) float64 {
	if u <= 0 {
		return 0
	}
	return math.Exp(math.Log(u) / n)
}

// first returns the first latency whose cum value reaches target.
func (c *batchCDF) first(cum []float64, target float64) core.Duration {
	i := sort.SearchFloat64s(cum, target)
	if i >= len(c.times) {
		i = len(c.times) - 1
	}
	return c.times[i]
}

// sampleAll draws WaitAll over n iterations: the slowest iteration's latency,
// and whether every iteration succeeded.
//
// All n succeed with chance pOK^n. Given that, the slowest has CDF
// (ok(t)/pOK)^n. Otherwise its CDF is (all(t)^n - ok(t)^n) / (1 - pOK^n).
func (c *batchCDF) sampleAll(n int64, rnd *rand.Rand) (core.Duration, bool) {
	nf := float64(n)
	pAll := powN(c.pOK, nf)
	if rnd.Float64() < pAll {
		return c.first(c.ok, c.pOK*rootN(rnd.Float64(), nf)), true
	}
	v := rnd.Float64()
	i := sort.Search(len(c.times), func(i int) bool {
		return (powN(c.all[i], nf)-powN(c.ok[i], nf))/(1-pAll) >= v
	})
	if i >= len(c.times) {
		i = len(c.times) - 1
	}
	return c.times[i], false
}

// sampleQuorum draws WaitQuorum(k) over n iterations, as WaitQuorum.Eval
// would from the n results: the k-th fastest success when k succeed, else
// the failure that rules k out.
//
// The number of successes m is Binomial(n, pOK). Given m, the k-th fastest
// of m successes sits at quantile U ~ Beta(k, m-k+1) of the success CDF.
// When m < k, the wait ends at failure number n-k+1 of the n-m failures.
func (c *batchCDF) sampleQuorum(n, k int64, rnd *rand.Rand) (core.Duration, bool) {
	m := binomial(n, c.pOK, rnd)
	if k <= m {
		u := betaDraw(float64(k), float64(m-k+1), rnd)
		return c.first(c.ok, u*c.pOK), true
	}
	f := n - m
	pFail := 1 - c.pOK
	if allowed := n - k; allowed >= 0 {
		u := betaDraw(float64(allowed+1), float64(f-allowed), rnd)
		return c.first(c.fail, u*pFail), false
	}
	// More are needed than run, so the wait ends at the last reply.
	var slowest core.Duration
	if m > 0 {
		slowest = c.first(c.ok, c.pOK*rootN(rnd.Float64(), float64(m)))
	}
	if f > 0 {
		slowest = math.Max(slowest, c.first(c.fail, pFail*rootN(rnd.Float64(), float64(f))))
	}
	return slowest, false
}

// binomial draws the number of successes in n trials of chance p: exactly
// for small n, from a Poisson for the rarer outcome when its mean is small,
// and from a normal otherwise.
func binomial(n int64, p float64, rnd *rand.Rand) int64 {
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return n
	}
	if n <= 64 {
		var m int64
		for range n {
			if rnd.Float64() < p {
				m++
			}
		}
		return m
	}
	q := math.Min(p, 1-p)
	mean := float64(n) * q
	var rare int64
	if mean < 30 {
		// Knuth's method: count uniform draws until their product falls
		// below e^-mean.
		limit, prod := math.Exp(-mean), rnd.Float64()
		for prod > limit && rare < n {
			rare++
			prod *= rnd.Float64()
		}
	} else {
		x := math.Round(mean + math.Sqrt(mean*(1-q))*rnd.NormFloat64())
		rare = int64(math.Max(0, math.Min(float64(n), x)))
	}
	if p <= 0.5 {
		return rare
	}
	return n - rare
}

// betaDraw draws from Beta(a, b) as X / (X + Y) with X ~ Gamma(a) and
// Y ~ Gamma(b).
func betaDraw(a, b float64, rnd *rand.Rand) float64 {
	x := gammaDraw(a, rnd)
	y := gammaDraw(b, rnd)
	return x / (x + y)
}

// gammaDraw draws from Gamma(a, 1) by Marsaglia and Tsang's method, with the
// usual boost for a < 1.
func gammaDraw(a float64, rnd *rand.Rand) float64 {
	if a < 1 {
		return gammaDraw(a+1, rnd) * math.Pow(rnd.Float64(), 1/a)
	}
	d := a - 1.0/3
	c := 1 / math.Sqrt(9*d)
	for {
		x := rnd.NormFloat64()
		v := 1 + c*x
		if v <= 0 {
			continue
		}
		v = v * v * v
		u := rnd.Float64()
		if u < 1-0.0331*x*x*x*x || math.Log(u) < 0.5*x*x+d*(1-v+math.Log(v)) {
			return d * v
		}
	}
}
