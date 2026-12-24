package wal

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"strings"
	"testing"
)

func sameRecord(a, b Record) bool { return equal(a, b) && a.Name == b.Name }

func frame(payload []byte) []byte {
	var h [8]byte
	binary.LittleEndian.PutUint32(h[0:4], uint32(len(payload)))
	binary.LittleEndian.PutUint32(h[4:8], crc32.Checksum(payload, castagnoli))
	return append(h[:], payload...)
}

func createSpacePayload(space uint64, name []byte) []byte {
	p := []byte{byte(TypeCreateSpace)}
	p = binary.LittleEndian.AppendUint64(p, 2) // lsn
	p = binary.LittleEndian.AppendUint64(p, 1) // txid
	p = binary.AppendUvarint(p, space)
	p = binary.AppendUvarint(p, uint64(len(name)))
	return append(p, name...)
}

func TestCreateSpaceRoundTrip(t *testing.T) {
	recs := []Record{
		{Type: TypeBegin, LSN: 1, TxID: 1},
		{Type: TypeCreateSpace, LSN: 2, TxID: 1, Space: 1, Name: "users"},
		{Type: TypeCreateSpace, LSN: 3, TxID: 1, Space: 2, Name: "users_by_email"},
		{Type: TypeCreateSpace, LSN: 4, TxID: 1, Space: 1<<32 - 1, Name: "héllo wörld"},
		{Type: TypeCreateSpace, LSN: 5, TxID: 1, Space: 9, Name: strings.Repeat("n", MaxSpaceNameSize)},
		{Type: TypePut, LSN: 6, TxID: 1, Space: 1, Key: []byte("u1"), Value: []byte("ada")},
		{Type: TypeCommit, LSN: 7, TxID: 1},
	}
	rd := bytes.NewReader(encodeAll(t, recs))
	for i, want := range recs {
		got, err := ReadRecord(rd)
		if err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
		if !sameRecord(got, want) {
			t.Fatalf("record %d: got %+v want %+v", i, got, want)
		}
	}
	if _, err := ReadRecord(rd); err != io.EOF {
		t.Fatalf("want io.EOF, got %v", err)
	}
}

func TestCreateSpaceRejectsInvalid(t *testing.T) {
	cases := map[string]Record{
		"zero space":             {Type: TypeCreateSpace, LSN: 1, TxID: 1, Name: "a"},
		"empty name":             {Type: TypeCreateSpace, LSN: 1, TxID: 1, Space: 1},
		"name too long":          {Type: TypeCreateSpace, LSN: 1, TxID: 1, Space: 1, Name: strings.Repeat("a", MaxSpaceNameSize+1)},
		"control character":      {Type: TypeCreateSpace, LSN: 1, TxID: 1, Space: 1, Name: "a\x01b"},
		"invalid utf8":           {Type: TypeCreateSpace, LSN: 1, TxID: 1, Space: 1, Name: "a\xffb"},
		"zero txid":              {Type: TypeCreateSpace, LSN: 1, Space: 1, Name: "a"},
		"carries key":            {Type: TypeCreateSpace, LSN: 1, TxID: 1, Space: 1, Name: "a", Key: []byte("k")},
		"carries value":          {Type: TypeCreateSpace, LSN: 1, TxID: 1, Space: 1, Name: "a", Value: []byte("v")},
		"put in system space":    {Type: TypePut, LSN: 1, TxID: 1, Key: []byte("k")},
		"delete in system space": {Type: TypeDelete, LSN: 1, TxID: 1, Key: []byte("k")},
		"name on put":            {Type: TypePut, LSN: 1, TxID: 1, Space: 1, Key: []byte("k"), Name: "x"},
		"name on commit":         {Type: TypeCommit, LSN: 1, TxID: 1, Name: "x"},
	}
	for name, r := range cases {
		if _, err := r.AppendTo(nil); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func TestCreateSpaceTornTailAtEveryOffset(t *testing.T) {
	r := Record{Type: TypeCreateSpace, LSN: 3, TxID: 2, Space: 5, Name: "orders"}
	data, err := r.AppendTo(nil)
	if err != nil {
		t.Fatal(err)
	}
	for cut := 0; cut < len(data); cut++ {
		_, err := ReadRecord(bytes.NewReader(data[:cut]))
		switch {
		case cut == 0 && err != io.EOF:
			t.Fatalf("cut=0: want io.EOF, got %v", err)
		case cut > 0 && !errors.Is(err, ErrTruncated):
			t.Fatalf("cut=%d: want ErrTruncated, got %v", cut, err)
		}
	}
}

func TestCreateSpaceBitFlipDetected(t *testing.T) {
	r := Record{Type: TypeCreateSpace, LSN: 3, TxID: 2, Space: 5, Name: "orders"}
	data, err := r.AppendTo(nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range data {
		for bit := 0; bit < 8; bit++ {
			mut := bytes.Clone(data)
			mut[i] ^= 1 << bit
			if _, err := ReadRecord(bytes.NewReader(mut)); err == nil {
				t.Fatalf("flip byte %d bit %d went undetected", i, bit)
			}
		}
	}
}

// Records with a valid CRC but a bad body must still be rejected.
func TestDecodeRejectsBadCreateSpaceWithValidCRC(t *testing.T) {
	if _, err := ReadRecord(bytes.NewReader(frame(createSpacePayload(1, []byte("ok"))))); err != nil {
		t.Fatalf("sanity: valid payload should decode, got %v", err)
	}
	bad := map[string][]byte{
		"invalid utf8":      createSpacePayload(1, []byte{'a', 0xff}),
		"control character": createSpacePayload(1, []byte("a\x00b")),
		"empty name":        createSpacePayload(1, nil),
		"zero space":        createSpacePayload(0, []byte("ok")),
		"huge space":        createSpacePayload(1<<33, []byte("ok")),
		"trailing byte":     append(createSpacePayload(1, []byte("ok")), 0),
	}
	for name, payload := range bad {
		_, err := ReadRecord(bytes.NewReader(frame(payload)))
		if !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: want ErrCorrupt, got %v", name, err)
		}
	}
}

// Anything the decoder accepts must be re-encodable.
func FuzzReadRecordCreateSpace(f *testing.F) {
	r := Record{Type: TypeCreateSpace, LSN: 2, TxID: 1, Space: 3, Name: "users"}
	b, _ := r.AppendTo(nil)
	f.Add(b)
	f.Add(frame(createSpacePayload(1, []byte("ok"))))
	f.Fuzz(func(t *testing.T, data []byte) {
		rd := bytes.NewReader(data)
		for {
			rec, err := ReadRecord(rd)
			if err != nil {
				return
			}
			if _, err := rec.AppendTo(nil); err != nil {
				t.Fatalf("decoded record cannot be re-encoded: %+v: %v", rec, err)
			}
		}
	})
}
