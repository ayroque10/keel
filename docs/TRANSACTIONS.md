# Transactions and guarantees

Source of truth: `txn/contract.go`.

## Isolation (weakest to strongest)

- `read-committed`
- `snapshot`
- `serializable`

## Durability

- `none`: memory only.
- `async`: fsync is batched. A crash may lose the most recent commits but must
  never corrupt data or reorder the log.
- `sync`: fsync completes before `Commit` returns.

## Enforcement

Each profile declares a `Requirement`. Each module/deployment declares
`Guarantees`. At open time the engine calls `Guarantees.Satisfies(Requirement)`
and refuses to start if it fails. The system never quietly runs with weaker
guarantees than were requested.

## Phase 1 model

Single writer, many readers, snapshot reads. This gives serializable writes
and snapshot-isolated reads, the same model as SQLite in WAL mode. Multi-writer
concurrency is a later decision (see OPEN_QUESTIONS.md).
