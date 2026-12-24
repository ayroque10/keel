# Testing strategy

## Levels

1. **Unit tests** for each package.
2. **Format tests** for the WAL: round trip, truncation at every byte offset,
   single bit flips, zero-filled tail, invalid records. (Done in `wal/`.)
3. **Fuzzing**: `FuzzReadRecord` must never panic on any input.
4. **Conformance suite**: one test suite every storage module must pass.
5. **Oracle tests**: random operation sequences run against a module and the
   in-memory map; results must match.
6. **Crash tests**: kill the process at random points (including mid-write
   and mid-fsync), restart, recover, compare with the oracle. Under `sync`
   durability no committed transaction may be lost.
7. **Benchmarks**: reproducible harness before any performance claim.

## Rules

- A bug found by a randomized test gets a deterministic regression test with the seed.
- Tests run with `-race`.
- No feature is done until its failure modes have tests, not only its happy path.

## Commands

```sh
go test ./...
go test -race ./...
go test ./wal -run xxx -fuzz FuzzReadRecord -fuzztime 30s
```
