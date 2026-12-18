package replaydata

import (
	"bytes"
	"compress/gzip"
	"os"
	"testing"
)

func TestQuality(t *testing.T) {
	if quality(0, 0) != 0 || quality(3, 4) != 75 || quality(5, 4) != 0 {
		t.Fatal("unbounded quality")
	}
}

func TestInvalidBook(t *testing.T) {
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	_, _ = z.Write([]byte(`{"600000":{"First":"2020-01-01","Last":"2020-04-30","Bars":{"2020-04-30":{"Status":"trade","Open":1,"High":1,"Low":1,"Close":1,"Volume":1,"Amount":1}}}}`))
	z.Close()
	if _, _, err := decodeBook(buf.Bytes()); err == nil {
		t.Fatal("accepted post-retirement quote")
	}
}
func TestActualRetired(t *testing.T) {
	path := os.Getenv("QL_VERIFY_BOOK")
	if path == "" {
		t.Skip()
	}
	blob, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	book, sha, e := decodeBook(blob)
	if e != nil || len(book) != 206 && len(book) != 1607 {
		t.Fatal(len(book), e)
	}
	t.Log("verified", sha)
}

func TestVersionedFiles(t *testing.T) {
	if !legacyBook("e28fdf54ecb0a674d19b2e5cfb337881ef64beecf158f96416fa5c901cc10622") || legacyBook("different") {
		t.Fatal("new snapshot still pointed at original file")
	}
}

func TestWideBoundary(t *testing.T) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte(`{"920000":{"First":"2020-01-02","Last":"","Bars":{}}}`))
	z.Close()
	if _, _, e := decodeBook(b.Bytes()); e != nil {
		t.Fatal(e)
	}
}
func TestWideQuality(t *testing.T) {
	r := Retirement{Dual: 3, Single: 1}
	if r.Quality(4, 5)["supplement_halt_dual_pct"] != 75 {
		t.Fatal("missing halt provenance")
	}
}
