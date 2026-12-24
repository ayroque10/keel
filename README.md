# Keel

A database built from swappable parts. Instead of one engine that tries to be
best at everything, a small set of fixed contracts (log, storage interface,
transaction guarantees) lets you pick the parts your workload needs:
embedded like SQLite, server like Postgres, analytics-oriented, and so on.

**Status:** Step 0. Contracts are defined and tested; no storage engine yet.

## Layout

| Path       | What it is                                                                          |
| ---------- | ----------------------------------------------------------------------------------- |
| `wal/`     | Write-ahead log record format (encode/decode, CRC, torn-write handling)             |
| `storage/` | Interface every storage module implements                                           |
| `txn/`     | Isolation and durability guarantees, and the check that refuses unsafe combinations |
| `docs/`    | Roadmap, architecture, formats, decisions, open questions                           |
| `cmd/`     | Binaries (placeholder)                                                              |

## Docs

Start with [docs/README.md](docs/README.md).

## Develop

```sh
go test ./...
go test ./wal -run xxx -fuzz FuzzReadRecord -fuzztime 30s
```
