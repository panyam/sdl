package services

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Flow reads and writes from several goroutines, as concurrent RPCs make
// them. Run with -race (CI does), it fails without DevEnv's flow lock (#163).
func TestDevEnvFlowStateIsSafeAcrossGoroutines(t *testing.T) {
	dev := newTestDevEnv()
	require.NoError(t, dev.LoadFile(testFixturePath("runtime_errors.sdl")))
	require.NoError(t, dev.Use("DivideByZero"))

	var wg sync.WaitGroup
	for range 2 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 20 {
				_, err := dev.EvaluateFlows("runtime")
				require.NoError(t, err)
			}
		}()
		go func() {
			defer wg.Done()
			for range 20 {
				_, err := dev.GetSystemDiagram()
				require.NoError(t, err)
				dev.GetFlowState()
			}
		}()
	}
	wg.Wait()
}

// A generator stopped by a failed call takes its traffic out of the flow
// rates when it stops, not at the next flow action (#163).
func TestDevEnvFailedGeneratorLeavesTheFlowRates(t *testing.T) {
	dev := newTestDevEnv()
	require.NoError(t, dev.LoadFile(testFixturePath("runtime_errors.sdl")))
	require.NoError(t, dev.Use("DivideByZero"))
	_, _, _, err := dev.StartAllGenerators()
	require.NoError(t, err)
	defer dev.StopAllGenerators()

	rate := func(key string) float64 {
		rates, _ := dev.GetFlowState()
		return rates[key]
	}
	require.Eventually(t, func() bool { return rate("app.Divide") == 0 }, 5*time.Second, 10*time.Millisecond)
	require.Equal(t, 200.0, rate("app.Ok"))
}
