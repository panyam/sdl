package runtime

import "testing"

const batchSDL = `
import Batcher from "@stdlib/common.sdl"
component Leaf {
  method A() Bool { return true }
  method B() Bool { return true }
}
component Server {
  uses batcher = Batcher(BatchSize = 32, Timeout = 50ms)
  uses leaf = Leaf()
  method Handle() Bool {
    self.leaf.A()
    self.batcher.Wait()
    self.leaf.B()
    return true
  }
}
system S(s Server) {}
`

func TestFlowRunsTheWorkAfterABatcherWaitOncePerBatch(t *testing.T) {
	// 1000/s fills a batch of 32 before the timeout. 100/s gathers 5 per 50ms.
	assertRates(t, flowRates(t, batchSDL, "s.Handle", 1000), map[string]float64{
		"s.leaf.A": 1000, "s.batcher.Wait": 1000, "s.leaf.B": 1000.0 / 32,
	})
	assertRates(t, flowRates(t, batchSDL, "s.Handle", 100), map[string]float64{
		"s.leaf.A": 100, "s.leaf.B": 20,
	})
}
