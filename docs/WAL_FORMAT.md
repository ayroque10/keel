# WAL record format (version 1)

Source of truth: `wal/record.go`. All integers are little-endian.

## Frame

```
+----------------+----------------+-----------------------------+
| length  uint32 | crc32c  uint32 | payload (length bytes)      |
+----------------+----------------+-----------------------------+
```

- `length` is the payload size, between 17 and `MaxPayload`.
- `crc32c` is CRC-32C (Castagnoli) over the payload only.

## Payload

```
type uint8 | lsn uint64 | txid uint64 | body
```

| Type        | Value | Body                                                            |
| ----------- | ----- | --------------------------------------------------------------- |
| Begin       | 1     | empty                                                           |
| Put         | 2     | `space uvarint`, `keylen uvarint`, key, `vallen uvarint`, value |
| Delete      | 3     | `space uvarint`, `keylen uvarint`, key                          |
| Commit      | 4     | empty                                                           |
| Abort       | 5     | empty                                                           |
| Checkpoint  | 6     | `upto uvarint`                                                  |
| CreateSpace | 7     | `space uvarint`, `namelen uvarint`, name (UTF-8)                |

## Rules

- `lsn` is never 0 and strictly increases along the log.
- `txid` is never 0, except on Checkpoint where it must be 0.
- Checkpoint `upto` must be in `1..lsn`.
- Space id 0 is reserved for the system catalog. Put and Delete must use a non-zero space.
- CreateSpace registers `space` -> `name` inside a transaction. It takes effect only if
  that transaction commits. Names are 1..255 bytes of UTF-8 with no control characters.
  Ids are never reused. Uniqueness of live names is enforced by the engine, not the format.
- Keys are 1..64 KiB. Values are 0..16 MiB. Empty keys are invalid.
- Trailing bytes after the body make a record corrupt.
- A decoded record that violates these rules is `ErrCorrupt` even if the CRC matches.

## Reading and errors

| Condition                                | Error          |
| ---------------------------------------- | -------------- |
| Stream ends exactly on a record boundary | `io.EOF`       |
| Stream ends inside header or payload     | `ErrTruncated` |
| Bad length, CRC mismatch, malformed body | `ErrCorrupt`   |

A zero-filled tail (preallocated file) reads as `ErrCorrupt` (length 0).

## Recovery policy (segment reader, Phase 1)

- `ErrTruncated` or `ErrCorrupt` **at the tail**, with nothing valid after it:
  treat as end of log (torn write). Truncate the file there.
- `ErrCorrupt` **followed by further valid records**: real corruption. Stop and
  report loudly; never silently skip.

## Versioning

`FormatVersion = 1`. The segment file header (Phase 1) will carry the version;
records themselves do not. Any change to the layout above bumps the version
and needs a DECISIONS entry.
