// Package page signs keyset positions for one owner, query and data revision.
package page

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

var Invalid = errors.New("invalid cursor")

func Sign(secret []byte, binding string, position int64) string {
	h := hmac.New(sha256.New, secret)
	n := strconv.FormatInt(position, 10)
	h.Write([]byte("mcp.page.v1\x00" + binding + "\x00" + n))
	return n + "." + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
func Parse(secret []byte, binding, cursor string) (int64, error) {
	if cursor == "" {
		return 0, nil
	}
	n, _, ok := strings.Cut(cursor, ".")
	p, err := strconv.ParseInt(n, 10, 64)
	if !ok || err != nil || p <= 0 || len(secret) < 32 || !hmac.Equal([]byte(cursor), []byte(Sign(secret, binding, p))) {
		return 0, Invalid
	}
	return p, nil
}
