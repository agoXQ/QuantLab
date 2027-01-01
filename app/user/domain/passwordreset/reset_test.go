package passwordreset

import (
	"strings"
	"testing"
	"time"
)

func TestBoundaries(t *testing.T) {
	issued := time.Unix(100000, 0)
	s := Snapshot{Actor: Account{ID: 1, Status: 1}, Target: Account{ID: 42, Status: 1}, Link: Link{State: "PENDING", Issued: issued, Next: issued.Add(time.Minute), Expires: issued.Add(15 * time.Minute)}}
	for _, sec := range []int{59, 60, 899, 900, 901} {
		s.Now = issued.Add(time.Duration(sec) * time.Second)
		if (s.State() == "PENDING") != (sec < 900) || (s.Remaining() > 0) != (sec < 60) {
			t.Fatal(sec)
		}
	}
	s.Now = issued
	key := []byte(strings.Repeat("p", 32))
	until := issued.Add(time.Minute).UTC().Format(time.RFC3339Nano)
	proof := s.Proof(key, until)
	if !s.Matches(key, until, proof) {
		t.Fatal("valid proof refused")
	}
	s.Revision++
	if s.Matches(key, until, proof) {
		t.Fatal("stale proof accepted")
	}
}
