# Decision log

Format: number, title, status, reason. Append new entries; do not rewrite history.

## 0001: Implement in Go

**Accepted.** Good concurrency primitives, simple deployment (static binary),
precedent in etcd, BoltDB, BadgerDB, CockroachDB. Cost: GC pauses, less control
over memory layout than Rust or C.

## 0002: The log is the source of truth

**Accepted.** Replication, backup, sync and change feeds become consumers of
one log instead of separate mechanisms per mode.

## 0003: Storage modules are state machines fed committed batches

**Accepted.** Keeps modules ignorant of transactions and recovery, so
layouts can be swapped. Cost: the engine owns commit and recovery logic.

## 0004: Profiles, not free mixing

**Accepted.** N modules times M deployment shapes is too large to test.
Offer a few named, tested profiles.

## 0005: CRC-32C per record, length-prefixed frames

**Accepted.** Hardware-accelerated on common CPUs, detects torn and
bit-flipped records. Not cryptographic; does not defend against tampering.

## 0006: Key-value core before SQL

**Accepted.** The risky parts are durability and recovery. SQL parsing and
planning come after the spine is trustworthy.

## 0007: Single writer first

**Accepted.** Simple, serializable writes, SQLite-like. Multi-writer is
deferred until there is a measured need.

## 0008: Stale `Apply` is an error, not a no-op

**Accepted.** A silent no-op can hide an engine bug. The engine skips
already-applied LSNs itself during recovery.

## 0009: Keyspace catalog lives in the log, materialized into storage

**Accepted.** Table and index names map to numeric `Space` ids through
`CreateSpace` records written inside a transaction. Creating a table is
therefore atomic with the writes that use it, and rolls back on abort.

Rules: id 0 is reserved for the system catalog; ids are never reused; names are
1..255 bytes of UTF-8 without control characters; uniqueness of live names is
enforced by the engine, not the format.

When a committed batch contains `CreateSpace`, the engine also writes the
mapping into space 0 through the normal `Store.Apply` path. The catalog then
survives log truncation, and storage modules need no catalog logic of their own.

Rejected: a catalog owned by each storage module. Every module would
reimplement it, and a replica could not rebuild it from the log alone.

Not yet covered: drop and rename. They will be new record types, ideally added
before the v0 format freeze, because readers reject unknown types.
