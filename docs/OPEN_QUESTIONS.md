# Open questions

Resolve these before freezing the contracts (end of Phase 0).

1. ~~Space ids vs names.~~ **Resolved, see DECISIONS.md 0009.** The catalog is
   written to the log as `CreateSpace` records and materialized into space 0.
2. **Large values.** 16 MiB inline limit. Do we need out-of-line blobs?
3. **Transaction interleaving in the log.** Records from concurrent
   transactions may interleave. With a single writer they will not. Is the
   format fine for multi-writer later, or does commit need a batch record?
4. **Group commit.** One fsync for many commits. Does it change the
   durability contract wording?
5. **Segment file header.** Magic number, format version, first LSN, checksum.
6. **Snapshot lifetime.** How long may a snapshot be held before it blocks
   log truncation or compaction?
7. **Replica contract.** What exactly does a replica need from the log, and
   what happens when it falls behind a truncated segment?
8. **Encryption at rest.** Per-record, per-segment, or out of scope?
