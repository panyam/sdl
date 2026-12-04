package runtime

import (
	"strings"
	"testing"
)

// Systems take parameters, so a batch target like "arch.server" is a dotted path (#72).
func TestRunCallInBatchesDottedTarget(t *testing.T) {
	sys, _ := loadSystem(t, "../../examples/contacts/contacts.sdl", "ContactsSystem")
	defer QuietTest(t)()

	results := RunCallInBatches(sys, "arch.server", "Lookup", 2, 5, 1, nil)
	if len(results) != 2 {
		t.Fatalf("expected 2 batches, got %d", len(results))
	}
	for i, batch := range results {
		if len(batch) != 5 {
			t.Fatalf("batch %d: expected 5 results, got %d", i, len(batch))
		}
	}
}

func TestRunCallInBatchesKeepsEveryBatchAcrossWorkers(t *testing.T) {
	sys, _ := loadSystem(t, "../../examples/contacts/contacts.sdl", "ContactsSystem")
	defer QuietTest(t)()

	results := RunCallInBatches(sys, "arch.server", "Lookup", 200, 2, 8, nil)
	if len(results) != 200 {
		t.Fatalf("expected 200 batches, got %d", len(results))
	}
}

func TestValidateCallTarget(t *testing.T) {
	sys, _ := loadSystem(t, "../../examples/contacts/contacts.sdl", "ContactsSystem")
	defer QuietTest(t)()

	if err := ValidateCallTarget(sys, "arch.server", "Lookup"); err != nil {
		t.Fatalf("arch.server.Lookup should resolve: %v", err)
	}
	if err := ValidateCallTarget(sys, "server", "Lookup"); err == nil || !strings.Contains(err.Error(), "did you mean arch.server") {
		t.Fatalf("server should fail with a hint for arch.server, got %v", err)
	}
	if err := ValidateCallTarget(sys, "arch.server", "Nope"); err == nil || !strings.Contains(err.Error(), "Nope") {
		t.Fatalf("arch.server.Nope should fail naming the method, got %v", err)
	}
}
