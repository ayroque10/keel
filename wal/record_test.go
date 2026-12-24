package wal

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func sampleRecords() []Record {
	return []Record{
		{Type: TypeBegin, LSN: 1, TxID: 7},
		{Type: TypePut, LSN: 2, TxID: 7, Space: 3, Key: []byte("alpha"), Value: []byte("one")},
		{Type: TypePut, LSN: 3, TxID: 7, Space: 3, Key: []byte("empty"), Value: nil},
		{Type: TypeDelete, LSN: 4, TxID: 7, Space: 3, Key: []byte("beta")},
		{Type: TypeCommit, LSN: 5, TxID: 7},
		{Type: TypeBegin, LSN: 6, TxID: 8},
		{Type: TypeAbort, LSN: 7, TxID: 8},
		{Type: TypeCheckpoint, LSN: 8, UpTo: 5},
		{Type: TypePut, LSN: 9, TxID: 9, Space: 1<<32 - 1, Key: bytes.Repeat([]byte{0xff}, 300), Value: bytes.Repeat([]byte{1}, 70000)},
	}
}

func equal(a, b Record) bool {
	return a.Type == b.Type && a.LSN == b.LSN && a.TxID == b.TxID &&
		a.Space == b.Space && a.UpTo == b.UpTo &&
		bytes.Equal(a.Key, b.Key) && bytes.Equal(a.Value, b.Value)
}

func encodeAll(t testing.TB, recs []Record) []byte {
	t.Helper()
	var buf []byte
	var err error
	for i := range recs {
		if buf, err = recs[i].AppendTo(buf); err != nil {
			t.Fatalf("encode %d: %v", i, err)
		}
	}
	return buf
}

func TestRoundTripStream(t *testing.T) {
	recs := sampleRecords()
	rd := bytes.NewReader(encodeAll(t, recs))
	for i, want := range recs {
		got, err := ReadRecord(rd)
		if err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
		if !equal(got, want) {
			t.Fatalf("record %d: got %+v want %+v", i, got, want)
		}
	}
	if _, err := ReadRecord(rd); err != io.EOF {
		t.Fatalf("want clean io.EOF at end, got %v", err)
	}
}

// A crash can cut the file anywhere. Every prefix must read as: some valid
// records, then either clean EOF (cut on a boundary) or ErrTruncated.
func TestTornTailAtEveryOffset(t *testing.T) {
	recs := sampleRecords()[:5]
	data := encodeAll(t, recs)
	for cut := 0; cut <= len(data); cut++ {
		rd := bytes.NewReader(data[:cut])
		var n int
		var err error
		for {
			_, err = ReadRecord(rd)
			if err != nil {
				break
			}
			n++
		}
		if cut == len(data) {
			if err != io.EOF || n != len(recs) {
				t.Fatalf("full file: n=%d err=%v", n, err)
			}
			continue
		}
		if err != io.EOF && !errors.Is(err, ErrTruncated) {
			t.Fatalf("cut=%d: want EOF or ErrTruncated, got %v", cut, err)
		}
		if n >= len(recs) {
			t.Fatalf("cut=%d: read all records from a truncated file", cut)
		}
	}
}

// Flipping any single bit of a record must be detected.
func TestBitFlipDetected(t *testing.T) {
	r := Record{Type: TypePut, LSN: 10, TxID: 4, Space: 2, Key: []byte("key"), Value: []byte("value")}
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

func TestZeroFilledTailIsNotARecord(t *testing.T) {
	_, err := ReadRecord(bytes.NewReader(make([]byte, 64)))
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("want ErrCorrupt, got %v", err)
	}
}

func TestEncodeRejectsInvalid(t *testing.T) {
	cases := map[string]Record{
		"zero lsn":             {Type: TypeBegin, TxID: 1},
		"zero txid":            {Type: TypeBegin, LSN: 1},
		"unknown type":         {Type: 99, LSN: 1, TxID: 1},
		"empty key":            {Type: TypePut, LSN: 1, TxID: 1},
		"key too big":          {Type: TypePut, LSN: 1, TxID: 1, Key: make([]byte, MaxKeySize+1)},
		"delete with value":    {Type: TypeDelete, LSN: 1, TxID: 1, Key: []byte("k"), Value: []byte("v")},
		"commit with key":      {Type: TypeCommit, LSN: 1, TxID: 1, Key: []byte("k")},
		"checkpoint with txid": {Type: TypeCheckpoint, LSN: 2, TxID: 1, UpTo: 1},
		"checkpoint past lsn":  {Type: TypeCheckpoint, LSN: 2, UpTo: 3},
		"checkpoint zero upto": {Type: TypeCheckpoint, LSN: 2},
		"begin with upto":      {Type: TypeBegin, LSN: 1, TxID: 1, UpTo: 1},
	}
	for name, r := range cases {
		if _, err := r.AppendTo(nil); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func FuzzReadRecord(f *testing.F) {
	for _, r := range sampleRecords()[:8] {
		b, _ := r.AppendTo(nil)
		f.Add(b)
	}
	f.Add([]byte{})
	f.Add(make([]byte, 40))
	f.Fuzz(func(t *testing.T, data []byte) {
		rd := bytes.NewReader(data)
		for {
			if _, err := ReadRecord(rd); err != nil {
				return // any error is fine; panics are not
			}
		}
	})
}
