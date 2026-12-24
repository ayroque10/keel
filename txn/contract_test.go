package txn

import (
	"errors"
	"testing"
)

func TestSatisfies(t *testing.T) {
	embedded := Guarantees{Isolation: Serializable, Durability: DurabilitySync}
	cache := Guarantees{Isolation: ReadCommitted, Durability: DurabilityNone}

	if err := embedded.Satisfies(Requirement{SnapshotIsolation, DurabilityAsync}); err != nil {
		t.Fatalf("stronger guarantees must satisfy weaker requirement: %v", err)
	}
	err := cache.Satisfies(Requirement{SnapshotIsolation, DurabilityNone})
	if !errors.Is(err, ErrUnsupportedGuarantee) {
		t.Fatalf("want ErrUnsupportedGuarantee for isolation, got %v", err)
	}
	err = cache.Satisfies(Requirement{ReadCommitted, DurabilitySync})
	if !errors.Is(err, ErrUnsupportedGuarantee) {
		t.Fatalf("want ErrUnsupportedGuarantee for durability, got %v", err)
	}
}
