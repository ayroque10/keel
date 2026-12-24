# Roadmap

Each phase has an **exit criterion**. Do not start the next phase until it holds.

## Phase 0: Contracts (current)
- [x] WAL record format, encoder/decoder, CRC32C, torn-tail semantics
- [x] Storage interface (`storage.Store`, `Snapshot`, `Iterator`)
- [x] Transaction guarantees and `Satisfies` check
- [x] Unit tests, bit-flip test, truncation-at-every-offset test, fuzz target
- [x] Docs skeleton
- [ ] Review contracts against the open questions in OPEN_QUESTIONS.md

**Exit:** contracts reviewed and frozen as v0 (changes after this need a DECISIONS entry).

## Phase 1: Embedded core (the spine)
- [ ] WAL segment files: append, fsync policy, rotation, recovery scan
- [ ] In-memory `storage.Store` (also the test oracle)
- [ ] Storage conformance test suite that any module must pass
- [ ] B-tree storage module (single file, copy-on-write or page cache + WAL)
- [ ] Engine: single writer, many readers, begin/put/delete/commit/abort
- [ ] Crash test: kill the process at random points, recover, compare with oracle
- [ ] Checkpointing and WAL truncation up to `DurableLSN`

**Exit:** randomized crash test passes for N hours; B-tree and in-memory
module agree on every operation.

## Phase 2: Prove modularity (the checkpoint)
Add exactly one of:
- [ ] LSM storage module passing the same conformance suite, or
- [ ] Log shipping: stream the WAL to a second process that rebuilds state.

**Exit:** the new module lands without changes to `wal/`, `txn/`, or the first
storage module. If it does not, fix the contracts now and record why in DECISIONS.md.

## Phase 3: Data model on top of keys
- [ ] Tables as keyspaces (`Space`), simple schema catalog
- [ ] Tiny SQL subset: CREATE TABLE, INSERT, SELECT ... WHERE, simple joins
- [ ] Secondary indexes as additional keyspaces

**Exit:** a small application can run on it end to end.

## Phase 4: Profiles
- [ ] `embedded`, `server` (network API + replicas via log), `analytics` (columnar)
- [ ] Profile validation at open time using `txn.Guarantees.Satisfies`
- [ ] Documentation of what each profile does and does not guarantee

**Exit:** each profile has a test suite and a documented guarantee table.

## Postponed (deliberately)
Distributed consensus, Postgres wire protocol, local-first sync / CRDTs,
cost-based query optimizer, online schema migration. Most can later be added as
consumers of the log.
