// Package wal defines the write-ahead log record format.
//
// The log is the source of truth of the database: storage modules, replicas,
// backups and change feeds are all consumers of it. This file is the wire/disk
// contract; see docs/WAL_FORMAT.md for the prose description.
//
// Frame layout (all integers little-endian):
//
//	+----------------+----------------+---------------------------+
//	| length  uint32 | crc32c  uint32 | payload (length bytes)    |
//	+----------------+----------------+---------------------------+
//
// The CRC (Castagnoli) covers the payload only. Payload layout:
//
//	type uint8 | lsn uint64 | txid uint64 | body (depends on type)
package wal

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
)

// Type identifies what a record means.
type Type uint8

const (
	TypeBegin       Type = iota + 1 // transaction started
	TypePut                         // key written inside a transaction
	TypeDelete                      // key removed inside a transaction
	TypeCommit                      // transaction committed; its ops become visible
	TypeAbort                       // transaction rolled back; its ops are discarded
	TypeCheckpoint                  // storage has durably applied everything up to UpTo
	TypeCreateSpace                 // new keyspace (table or index) registered inside a transaction
)

func (t Type) String() string {
	switch t {
	case TypeBegin:
		return "begin"
	case TypePut:
		return "put"
	case TypeDelete:
		return "delete"
	case TypeCommit:
		return "commit"
	case TypeAbort:
		return "abort"
	case TypeCheckpoint:
		return "checkpoint"
	case TypeCreateSpace:
		return "create-space"
	}
	return fmt.Sprintf("type(%d)", uint8(t))
}

// Limits. They bound memory use when decoding untrusted or corrupt bytes.
const (
	FormatVersion = 1

	MaxKeySize   = 64 << 10 // 64 KiB
	MaxValueSize = 16 << 20 // 16 MiB

	headerSize   = 8
	fixedPayload = 1 + 8 + 8
	// MaxPayload is a generous upper bound on one encoded payload.
	MaxPayload = fixedPayload + 3*binary.MaxVarintLen64 + MaxKeySize + MaxValueSize
)

var (
	// ErrTruncated means the stream ended in the middle of a record. At the
	// tail of the log this is the normal result of a torn write.
	ErrTruncated = errors.New("wal: truncated record")
	// ErrCorrupt means the bytes are present but wrong (bad CRC, bad length,
	// malformed body).
	ErrCorrupt = errors.New("wal: corrupt record")
	// ErrInvalid means a Record value cannot be encoded.
	ErrInvalid = errors.New("wal: invalid record")
)

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// Record is one log entry. Which fields are meaningful depends on Type:
//
//	Begin, Commit, Abort: LSN, TxID
//	Put:                  LSN, TxID, Space, Key, Value
//	Delete:               LSN, TxID, Space, Key
//	Checkpoint:           LSN, UpTo   (TxID must be 0)
//	CreateSpace:          LSN, TxID, Space, Name
type Record struct {
	Type  Type
	LSN   uint64 // log sequence number, strictly increasing, never 0
	TxID  uint64 // transaction id, never 0 except for Checkpoint
	Space uint32 // keyspace (table/index) id; Put, Delete, CreateSpace; 0 is reserved
	Key   []byte
	Value []byte
	UpTo  uint64 // Checkpoint only: highest LSN durably applied by storage
	Name  string // CreateSpace only: unique keyspace name (1..255 bytes of UTF-8)
}

func (r *Record) validate() error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
	}
	if r.LSN == 0 {
		return bad("LSN must be non-zero")
	}
	hasKV := r.Type == TypePut || r.Type == TypeDelete
	switch r.Type {
	case TypeBegin, TypeCommit, TypeAbort, TypePut, TypeDelete, TypeCreateSpace:
		if r.TxID == 0 {
			return bad("%s needs a non-zero TxID", r.Type)
		}
		if r.UpTo != 0 {
			return bad("%s must not set UpTo", r.Type)
		}
	case TypeCheckpoint:
		if r.TxID != 0 {
			return bad("checkpoint must have TxID 0")
		}
		if r.UpTo == 0 || r.UpTo > r.LSN {
			return bad("checkpoint UpTo must be in 1..LSN")
		}
	default:
		return bad("unknown type %d", uint8(r.Type))
	}
	if r.Type != TypeCreateSpace && r.Name != "" {
		return bad("%s must not carry a name", r.Type)
	}
	if r.Type == TypeCreateSpace {
		if len(r.Key) != 0 || len(r.Value) != 0 {
			return bad("create-space must not carry key/value")
		}
		if r.Space == SystemSpace {
			return bad("space id 0 is reserved for the system catalog")
		}
		return validateSpaceName(r.Name)
	}
	if !hasKV {
		if r.Space != 0 || len(r.Key) != 0 || len(r.Value) != 0 {
			return bad("%s must not carry space/key/value", r.Type)
		}
		return nil
	}
	if r.Space == SystemSpace {
		return bad("space id 0 is reserved for the system catalog")
	}
	if len(r.Key) == 0 {
		return bad("key must not be empty")
	}
	if len(r.Key) > MaxKeySize {
		return bad("key is %d bytes, max %d", len(r.Key), MaxKeySize)
	}
	if r.Type == TypeDelete && len(r.Value) != 0 {
		return bad("delete must not carry a value")
	}
	if len(r.Value) > MaxValueSize {
		return bad("value is %d bytes, max %d", len(r.Value), MaxValueSize)
	}
	return nil
}

// AppendTo encodes r as a framed record and appends it to dst.
func (r *Record) AppendTo(dst []byte) ([]byte, error) {
	if err := r.validate(); err != nil {
		return dst, err
	}
	start := len(dst)
	dst = append(dst, make([]byte, headerSize)...)
	payloadStart := len(dst)

	dst = append(dst, byte(r.Type))
	dst = binary.LittleEndian.AppendUint64(dst, r.LSN)
	dst = binary.LittleEndian.AppendUint64(dst, r.TxID)
	switch r.Type {
	case TypePut, TypeDelete:
		dst = binary.AppendUvarint(dst, uint64(r.Space))
		dst = binary.AppendUvarint(dst, uint64(len(r.Key)))
		dst = append(dst, r.Key...)
		if r.Type == TypePut {
			dst = binary.AppendUvarint(dst, uint64(len(r.Value)))
			dst = append(dst, r.Value...)
		}
	case TypeCheckpoint:
		dst = binary.AppendUvarint(dst, r.UpTo)
	case TypeCreateSpace:
		dst = binary.AppendUvarint(dst, uint64(r.Space))
		dst = binary.AppendUvarint(dst, uint64(len(r.Name)))
		dst = append(dst, r.Name...)
	}

	payload := dst[payloadStart:]
	binary.LittleEndian.PutUint32(dst[start:], uint32(len(payload)))
	binary.LittleEndian.PutUint32(dst[start+4:], crc32.Checksum(payload, castagnoli))
	return dst, nil
}

// ReadRecord reads and verifies one framed record.
//
// It returns io.EOF only when the stream ends exactly on a record boundary,
// ErrTruncated if it ends inside a record, and ErrCorrupt if the bytes fail
// verification. The returned Key and Value are freshly allocated.
//
// Recovery policy (implemented by the segment reader, not here): ErrTruncated
// or ErrCorrupt at the tail ends the log; the same errors followed by further
// valid records mean real corruption and must stop recovery loudly.
func ReadRecord(rd io.Reader) (Record, error) {
	var hdr [headerSize]byte
	if _, err := io.ReadFull(rd, hdr[:]); err != nil {
		switch err {
		case io.EOF:
			return Record{}, io.EOF
		case io.ErrUnexpectedEOF:
			return Record{}, ErrTruncated
		}
		return Record{}, err
	}
	length := binary.LittleEndian.Uint32(hdr[0:4])
	sum := binary.LittleEndian.Uint32(hdr[4:8])
	if length < fixedPayload || length > MaxPayload {
		return Record{}, fmt.Errorf("%w: bad length %d", ErrCorrupt, length)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(rd, payload); err != nil {
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return Record{}, ErrTruncated
		}
		return Record{}, err
	}
	if crc32.Checksum(payload, castagnoli) != sum {
		return Record{}, fmt.Errorf("%w: checksum mismatch", ErrCorrupt)
	}
	return decodePayload(payload)
}

func decodePayload(p []byte) (Record, error) {
	corrupt := func(msg string) (Record, error) {
		return Record{}, fmt.Errorf("%w: %s", ErrCorrupt, msg)
	}
	rec := Record{
		Type: Type(p[0]),
		LSN:  binary.LittleEndian.Uint64(p[1:9]),
		TxID: binary.LittleEndian.Uint64(p[9:17]),
	}
	body := p[fixedPayload:]

	switch rec.Type {
	case TypePut, TypeDelete:
		space, n := binary.Uvarint(body)
		if n <= 0 || space > math.MaxUint32 {
			return corrupt("bad space")
		}
		rec.Space = uint32(space)
		var err error
		if rec.Key, body, err = readBytes(body[n:]); err != nil {
			return corrupt("bad key")
		}
		if rec.Type == TypePut {
			if rec.Value, body, err = readBytes(body); err != nil {
				return corrupt("bad value")
			}
		}
	case TypeCreateSpace:
		space, n := binary.Uvarint(body)
		if n <= 0 || space > math.MaxUint32 {
			return corrupt("bad space")
		}
		rec.Space = uint32(space)
		name, rest, err := readBytes(body[n:])
		if err != nil {
			return corrupt("bad name")
		}
		rec.Name = string(name)
		body = rest
	case TypeCheckpoint:
		upTo, n := binary.Uvarint(body)
		if n <= 0 {
			return corrupt("bad checkpoint")
		}
		rec.UpTo = upTo
		body = body[n:]
	}
	if len(body) != 0 {
		return corrupt("trailing bytes")
	}
	if err := rec.validate(); err != nil {
		return Record{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	return rec, nil
}

// readBytes reads a uvarint-length-prefixed byte string. The result aliases b.
func readBytes(b []byte) (data, rest []byte, err error) {
	n, w := binary.Uvarint(b)
	if w <= 0 {
		return nil, nil, ErrCorrupt
	}
	b = b[w:]
	if n > uint64(len(b)) {
		return nil, nil, ErrCorrupt
	}
	return b[:n:n], b[n:], nil
}
