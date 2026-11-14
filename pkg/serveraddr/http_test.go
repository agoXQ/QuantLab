package serveraddr

import "testing"

func TestHTTPHost(t *testing.T) {
	for _, host := range []string{"", "127.0.0.1", "::1"} {
		t.Setenv("QUANTLAB_HTTP_HOST", host)
		expected := "0.0.0.0:8000"
		if host == "127.0.0.1" {
			expected = "127.0.0.1:8000"
		}
		if host == "::1" {
			expected = "[::1]:8000"
		}
		if got := HTTP(8000); got != expected {
			t.Fatalf("got %s want %s", got, expected)
		}
	}
}
