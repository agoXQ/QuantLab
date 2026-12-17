package transport

import "testing"

func TestCapitalDecimal(t *testing.T) {
	for raw, want := range map[string]int64{"0.01": 1, "1e-2": 1, "100000": 10000000, "100000.01": 10000001, "1e12": 100000000000000} {
		if n, ok := parseFen([]byte(raw)); !ok || n != want {
			t.Fatal(raw, n, ok)
		}
	}
	for _, s := range []string{"null", "0", "-2", "1e-3", "1.001", "1000000000000.001", "1000000000000.01", "1e100000", "true", "`1`", "\"1\""} {
		if _, ok := parseFen([]byte(s)); ok {
			t.Fatal(s)
		}
	}
}
func TestCapitalEcho(t *testing.T) {
	d := object{"sources": object{"capital": "platform"}, "capital": 1e6}
	if capitalConfirmed(d, 100000000) {
		t.Fatal("legacy value accepted")
	}
	d["sources"] = object{"capital": "options"}
	if capitalConfirmed(d, 10000000) {
		t.Fatal("different amount accepted")
	}
	if !capitalConfirmed(d, 100000000) {
		t.Fatal("matching value rejected")
	}
}
