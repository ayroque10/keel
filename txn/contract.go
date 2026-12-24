// Package txn defines the transaction guarantees a profile can promise and
// a module can honor. The engine checks Satisfies at open time and refuses
// combinations that would silently weaken a guarantee.
package txn

import (
	"errors"
	"fmt"
)

var ErrUnsupportedGuarantee = errors.New("txn: guarantee not supported")

// Isolation levels, weakest to strongest.
type Isolation uint8

const (
	ReadCommitted Isolation = iota + 1
	SnapshotIsolation
	Serializable
)

func (i Isolation) String() string {
	switch i {
	case ReadCommitted:
		return "read-committed"
	case SnapshotIsolation:
		return "snapshot"
	case Serializable:
		return "serializable"
	}
	return fmt.Sprintf("isolation(%d)", uint8(i))
}

// Durability describes what "committed" means after a crash.
type Durability uint8

const (
	// DurabilityNone: memory only; everything is lost on restart.
	DurabilityNone Durability = iota + 1
	// DurabilityAsync: fsync is batched. A crash may lose the most recent
	// commits but must never corrupt or reorder the log.
	DurabilityAsync
	// DurabilitySync: fsync completes before Commit returns.
	DurabilitySync
)

func (d Durability) String() string {
	switch d {
	case DurabilityNone:
		return "none"
	case DurabilityAsync:
		return "async"
	case DurabilitySync:
		return "sync"
	}
	return fmt.Sprintf("durability(%d)", uint8(d))
}

// Guarantees is what a module or deployment mode can actually provide.
type Guarantees struct {
	Isolation  Isolation
	Durability Durability
}

// Requirement is the minimum a caller or profile demands.
type Requirement struct {
	MinIsolation  Isolation
	MinDurability Durability
}

// Satisfies returns nil if g meets r, or an error wrapping
// ErrUnsupportedGuarantee that says which guarantee falls short.
func (g Guarantees) Satisfies(r Requirement) error {
	if g.Isolation < r.MinIsolation {
		return fmt.Errorf("%w: need isolation >= %s, have %s",
			ErrUnsupportedGuarantee, r.MinIsolation, g.Isolation)
	}
	if g.Durability < r.MinDurability {
		return fmt.Errorf("%w: need durability >= %s, have %s",
			ErrUnsupportedGuarantee, r.MinDurability, g.Durability)
	}
	return nil
}
