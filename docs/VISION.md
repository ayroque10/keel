# Vision

## Problem

Existing databases make tradeoffs that are right for their target and wrong
for others:

- **SQLite**: no network, one writer, no built-in replication.
- **Postgres**: operationally heavy; scaling writes past one node is hard.
- **LSM stores**: fast writes, more complex reads and space use.
- **Columnar engines**: great analytics, poor at many small transactions.
- **Distributed SQL**: strong consistency, but every write pays for coordination.

No single design avoids all of these, because the weaknesses are the other
side of design choices.

## Idea

Do not build one engine that is secretly best at everything. Build one project
where the user chooses the part they need, on top of contracts that never
change:

1. One **log** that every mode produces and consumes.
2. One **storage interface** that layouts (B-tree, LSM, columnar, memory) implement.
3. One **transaction contract** where each mode states what it guarantees and
   the system refuses what it cannot honor.

Embedded, server and analytics become _profiles_ built from the same parts.

## Non-goals (for now)

- Matching Postgres or SQLite feature for feature.
- Distributed consensus, multi-region operation.
- Arbitrary mixing of every module with every deployment shape.
- Being a drop-in replacement for any existing database.

## Success looks like

- A second storage module can be added without changing the log, the
  transaction layer, or the first module.
- Crash-recovery tests that kill the process mid-write never lose a committed
  transaction (under sync durability) and never corrupt data.
- A user can read the profile docs and know exactly what they are and are not getting.
