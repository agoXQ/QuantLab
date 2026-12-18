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
	if e != nil || len(book) != 206 {
		t.Fatal(len(book), e)
	}
	t.Log("verified", sha)
}
