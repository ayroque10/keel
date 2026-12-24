# AGENTS.md

Handoff and working agreement for any AI agent (or new contributor) continuing
this project. Read this first, then `docs/README.md`.

## 1. What this project is

**keel** is a database built from swappable parts, written in Go. The goal is
not one engine that is best at everything. A few fixed contracts let the user
pick the parts their workload needs (embedded like SQLite, server like Postgres,
analytics-oriented, and so on).

The three contracts that never change:

1. **One log.** The write-ahead log is the source of truth. Storage, replicas,
   backups and change feeds are all consumers of it.
2. **One storage interface.** B-tree, LSM, columnar and in-memory modules all
   implement `storage.Store`.
3. **One transaction contract.** Each module/profile states what it guarantees.
   The system refuses combinations it cannot honor instead of silently weakening them.

Honest framing: this is an early-stage project testing whether a log-centered
modular design is viable. Do not make or repeat claims that it beats existing
databases. Performance claims need a reproducible benchmark first.

## 2. Current status

**Phase 0 (contracts): nearly done. No storage engine exists yet.**

Done:

- WAL record format with encoder/decoder, CRC-32C, torn-tail semantics (`wal/`)
- Storage interface (`storage/`)
- Transaction guarantee types and `Satisfies` check (`txn/`)
- Unit tests, bit-flip test, truncation-at-every-offset test, fuzz targets
- `docs/` folder, `Taskfile.yml`
- Decision 0009 (keyspace catalog lives in the log): delivered as a Python patch
  script that adds the `CreateSpace` record type (type 7), `wal/catalog.go`,
  `wal/catalog_test.go` and the doc updates.

**Verify before assuming:** check that `wal/record.go` contains `TypeCreateSpace`
and that `docs/DECISIONS.md` has entry 0009. If not, the patch was not applied;
ask the maintainer before re-implementing it.

Not done: everything in Phases 1 to 4 of `docs/ROADMAP.md`.

## 3. Repository layout

| Path           | Purpose                                                                  |
| -------------- | ------------------------------------------------------------------------ |
| `wal/`         | Record format: frame, CRC, encode/decode, validation, catalog name rules |
| `storage/`     | `Store`, `Snapshot`, `Iterator`, `Batch`, `Op`, `Capabilities`           |
| `txn/`         | `Isolation`, `Durability`, `Guarantees`, `Requirement`, `Satisfies`      |
| `cmd/`         | Placeholder binary (prints a status line)                                |
| `docs/`        | Vision, roadmap, architecture, formats, decisions, open questions        |
| `Taskfile.yml` | Dev commands (see below)                                                 |

Check `go.mod` for the actual module path. The project was prototyped under the
name `modulardb`; the maintainer renamed it to `keel`.

## 4. Commands

Requires [Task](https://taskfile.dev) and Go.

```sh
task check        # fmt check + vet + tests. Run before saying anything is done.
task test         # go test ./...
task test:race    # race detector (needs cgo and a C compiler)
task fuzz         # fuzz the WAL decoder; task fuzz FUZZTIME=2m for longer
task cover        # coverage summary
task fmt          # gofmt -w .
task build        # build into ./bin
```

## 5. Invariants (do not break without a DECISIONS.md entry)

**Log and format**

- Frame: `length u32 | crc32c u32 | payload`. Payload: `type u8 | lsn u64 | txid u64 | body`. Little-endian.
- Record types: 1 Begin, 2 Put, 3 Delete, 4 Commit, 5 Abort, 6 Checkpoint, 7 CreateSpace.
- LSN is never 0 and strictly increases. TxID is never 0 except on Checkpoint (must be 0).
- Space id 0 is reserved for the system catalog. User Put/Delete may not target it.
- `ReadRecord` returns `io.EOF` only on a clean record boundary, `ErrTruncated`
  if the stream ends inside a record, `ErrCorrupt` for bad bytes. A decoded
  record that fails validation is `ErrCorrupt` even when the CRC matches.
- Recovery policy: a bad record at the **tail** is a torn write, so end the log
  there. A bad record **followed by valid records** is real corruption. Stop and
  report loudly; never skip silently.
- Format is still version 1 and not frozen. After the v0 freeze, any layout
  change bumps `FormatVersion` and needs a decision entry. Old readers reject
  unknown record types.

**Storage modules**

- A module is a state machine fed **committed** batches in strictly increasing
  LSN order. It does not know about transactions or recovery.
- Stale `Apply` (LSN not greater than applied) returns `ErrStaleApply`. It is
  an error, not a no-op. The engine skips already-applied LSNs during recovery.
- The log may only be truncated up to `DurableLSN()` (and not past what replicas
  or backups still need).
- The engine materializes catalog changes into space 0 through the normal
  `Apply` path, so the catalog survives log truncation.

**Transactions**

- Phase 1 model is single writer, many readers, snapshot reads.
- Profiles declare a `Requirement`; modules declare `Guarantees`. Open fails if
  `Satisfies` fails. Never run with weaker guarantees than were requested.

## 6. Decisions already made

Full text in `docs/DECISIONS.md`. Summary:

| #    | Decision                                                                     |
| ---- | ---------------------------------------------------------------------------- |
| 0001 | Implement in Go                                                              |
| 0002 | The log is the source of truth                                               |
| 0003 | Storage modules are state machines fed committed batches                     |
| 0004 | Named profiles, not free mixing of modules and deployments                   |
| 0005 | CRC-32C per record, length-prefixed frames                                   |
| 0006 | Key-value core before SQL                                                    |
| 0007 | Single writer first                                                          |
| 0008 | Stale `Apply` is an error                                                    |
| 0009 | Keyspace catalog lives in the log (`CreateSpace`), materialized into space 0 |

Do not relitigate these casually. If you think one is wrong, write down why in
`DECISIONS.md` and raise it with the maintainer.

## 7. What to do next

In order:

1. Resolve the remaining open questions that touch the format, mainly
   **#3** (transaction interleaving and multi-writer, does the format need a
   batch/commit record?) and **#5** (segment file header: magic, version, first
   LSN, checksum). Consider adding `DropSpace` before the freeze. Then freeze
   contracts as v0. See `docs/OPEN_QUESTIONS.md`.
2. **In-memory `storage.Store`.** It is also the test oracle for everything after it.
3. **Storage conformance test suite.** One shared suite every module must pass.
4. **WAL segment files:** append, fsync policy, rotation, recovery scan implementing the torn-tail policy above.
5. **Engine v0:** single writer, begin/put/delete/commit/abort, recovery on startup.
6. **Crash tests:** kill at random points, recover, compare with the oracle.
7. Only then the B-tree module, then **Phase 2**: one more module (LSM or log shipping) that lands without touching `wal/`, `txn/` or the first module. That is the test of whether the architecture works.

Deliberately postponed: distributed consensus, Postgres wire protocol, sync/CRDTs,
cost-based optimizer, online schema migration, SQL. Do not start these early.

## 8. Working agreements

- **Keep scope tight.** Finish the current phase's exit criterion before the next phase.
- **Tests come with the code.** Cover failure modes (crash, truncation,
  corruption), not just the happy path. A bug found by a randomized test gets a
  deterministic regression test with the seed.
- **Run `task check` before reporting done.** Report what you actually ran and
  what it printed. Do not claim a result you did not observe.
- **Docs and code must agree.** If you change behavior, update the matching doc
  in the same change. Disagreement between them is a bug.
- **Record decisions.** Append to `docs/DECISIONS.md`; never rewrite history.
- **Do not silently weaken a guarantee** (isolation, durability, checksum
  coverage) to make something simpler or faster.
- **Say what you did not verify.** If something could not be tested in your
  environment, say so plainly.

## 9. How the maintainer works with you

- Develops on Fedora Linux in `~/Projects/keel`. The AI environment that built
  the first version is a sandbox with no access to `go.dev`; Go there came from conda-forge.
- Prefers explanations that are concise, with the reasoning for any design choice.
- When delegating a choice ("go for the best long-term option"), pick one,
  explain why, and record it as a decision.
- Prefers changes delivered as a **copy-pasteable terminal command**, usually a
  Python script that edits files in place. Such scripts should:
  - be run from the repo root and fail early with a clear message if not;
  - verify every anchor string matches exactly once and **change nothing** if any
    anchor is missing;
  - refuse to run twice (idempotent);
  - use spaces, not tab characters, in pasted text (terminals can mangle tabs),
    and finish by running `gofmt -w`, `go vet` and `go test`;
  - be tested on a copy of the repo before being handed over.

## 10. Known gotchas

- `go test -race` needs cgo. The conda-forge "nocgo" Go build used in the
  sandbox needs `CGO_ENABLED=1 CC=gcc`; a normal Go install on Fedora with gcc works.
- `gofmt` realigns comment columns in const blocks and struct fields. After
  patching Go files, run `task fmt`.
- Zero-filled file tails (preallocated segments) decode as `ErrCorrupt` (length 0).
  The segment reader must treat that as end of log.
- Keys are 1..64 KiB, values 0..16 MiB, space names 1..255 bytes of UTF-8 with
  no control characters. Empty keys are invalid.
- The Taskfile avoids the module name on purpose; keep it that way.
