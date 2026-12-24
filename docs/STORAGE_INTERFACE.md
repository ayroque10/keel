# Storage interface

Source of truth: `storage/storage.go`.

A storage module is a **state machine fed by the log**. It does not decide
what is committed; the engine gives it committed batches in LSN order.

## Contract

- `Apply(batch)`: atomic. Either every op in the batch is applied or none is.
  Batch LSNs must strictly increase; otherwise `ErrStaleApply`. The engine
  skips already-applied LSNs during recovery, the module does not.
- `AppliedLSN()`: highest LSN applied, possibly only in memory.
- `Sync()` / `DurableLSN()`: after `Sync` returns, everything up to the
  applied LSN survives a crash. The log may only be truncated up to `DurableLSN`.
- `Snapshot()`: stable view at one LSN. Writes applied later are not visible
  through it. `Release()` must be called.
- `Scan(space, start, end)`: half-open range `[start, end)`; ascending byte
  order if `Capabilities().OrderedScan`.
- Keys and values are opaque bytes. `Space` namespaces tables and indexes.

## Capabilities

`OrderedScan`, `SnapshotReads`, `Persistent`. The engine checks them against
the chosen profile and refuses to open if a required one is missing.

## Conformance suite (Phase 1)

Every module must pass one shared test suite: apply/get/delete, ordered
scans, snapshot isolation, crash/reopen (persistent modules), and agreement
with the in-memory oracle on randomized operation sequences. A module that
cannot pass it is not a storage module.
