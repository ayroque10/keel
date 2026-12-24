# Architecture

## Principle

**The log is the source of truth.** Everything else is derived from it.

```
        clients (embedded API / network API)
                      |
                +-----v------+
                |   engine   |   transactions, locking, profiles
                +-----+------+
                      |  commit
                +-----v------+
                |    WAL     |   append, fsync, recovery
                +--+------+--+
                   |      |
        committed  |      |  committed records
        batches    |      +----------------> replicas, backups, change feeds
                +--v------------+
                | storage.Store |   B-tree | LSM | columnar | memory
                +---------------+
```

## Write path

1. Engine appends `Begin`, `Put`/`Delete`..., `Commit` to the WAL.
2. Durability policy decides when fsync happens (see TRANSACTIONS.md).
3. After commit, the engine builds a `storage.Batch` and calls `Store.Apply`.
4. `Commit` returns to the caller according to the durability level.

## Read path

Readers take a `Store.Snapshot()` and read from it. They never touch the log.

## Recovery

1. Read `DurableLSN` from the storage module.
2. Scan the WAL from the last checkpoint. Group records by transaction.
3. Apply batches for committed transactions with LSN > `DurableLSN`, in order.
   Committed `CreateSpace` records are applied as writes to the reserved catalog
   space (0), so the catalog survives log truncation.
4. Discard transactions with no `Commit` (in-flight at crash) and aborted ones.
5. Stop at the first torn or corrupt tail record (rules in WAL_FORMAT.md).

## Checkpointing

`Store.Sync()` makes applied state durable and advances `DurableLSN`. The
engine then writes a `Checkpoint` record and may delete log segments whose
records are all <= `DurableLSN` (and not needed by replicas or backups).

## Package map

- `wal/`: record format (and, in Phase 1, segment files and recovery)
- `storage/`: the interface every module implements
- `txn/`: guarantees and the open-time compatibility check
- `engine/` (planned): ties it all together

## What is deliberately not here yet

Query language, network protocol, replication transport, schema catalog.
