// Package storage defines the interface every storage module implements.
//
// Key idea: a storage module is a state machine fed by the log. It never
// decides what is committed; the engine hands it committed batches in LSN
// order. B-tree, LSM, columnar and in-memory modules differ only in how they
// lay data out, so they can be swapped without touching the log, the
// transaction layer, or replication.
package storage

import "errors"

var (
	ErrNotFound   = errors.New("storage: key not found")
	ErrClosed     = errors.New("storage: closed")
	ErrStaleApply = errors.New("storage: batch LSN is not greater than applied LSN")
)

type OpKind uint8

const (
	OpPut OpKind = iota + 1
	OpDelete
)

// Op is one mutation inside a committed batch.
type Op struct {
	Kind  OpKind
	Space uint32
	Key   []byte
	Value []byte // OpPut only
}

// Batch is the full effect of one committed transaction.
type Batch struct {
	LSN uint64 // LSN of the commit record
	Ops []Op
}

// Capabilities lets the engine refuse a profile a module cannot honor
// instead of silently weakening a guarantee.
type Capabilities struct {
	OrderedScan   bool // Scan returns keys in ascending byte order
	SnapshotReads bool // Snapshot gives a stable point-in-time view
	Persistent    bool // data survives process restart (after Sync)
}

// Store is implemented by every storage module.
type Store interface {
	// Apply atomically applies a committed batch. Batches must arrive in
	// strictly increasing LSN order; otherwise ErrStaleApply.
	Apply(b Batch) error

	// AppliedLSN is the highest LSN applied (possibly only in memory).
	AppliedLSN() uint64

	// Sync makes everything applied so far durable and advances DurableLSN.
	Sync() error

	// DurableLSN is the highest LSN guaranteed to survive a crash. The log
	// may only be truncated up to this value.
	DurableLSN() uint64

	// Snapshot returns a stable read view. Callers must Release it.
	Snapshot() (Snapshot, error)

	Capabilities() Capabilities
	Close() error
}

// Snapshot is a consistent read view at one LSN.
type Snapshot interface {
	// Get returns ErrNotFound if the key does not exist.
	Get(space uint32, key []byte) ([]byte, error)
	// Scan iterates keys in [start, end). A nil start or end means unbounded.
	Scan(space uint32, start, end []byte) Iterator
	// LSN is the log position this view reflects.
	LSN() uint64
	Release()
}

// Iterator walks a key range. Key and Value are valid until the next call
// to Next or Close.
type Iterator interface {
	Next() bool
	Key() []byte
	Value() []byte
	Err() error
	Close() error
}
