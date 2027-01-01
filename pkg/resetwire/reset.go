// Package resetwire defines the private, non-retrying password reset transport.
package resetwire

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const Admin = "/api/v1/admin/password-reset/"
const Public = "/api/v1/password-reset/"

type Config struct {
	Origin, Socket, Digest string
	ProtectedIDs           []int64
}

func Load() (Config, error) {
	c := Config{Origin: os.Getenv("QUANTLAB_RESET_ORIGIN"), Socket: os.Getenv("QUANTLAB_RESET_SOCKET")}
	u, e := url.Parse(c.Origin)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || "https://"+u.Host != c.Origin || !filepath.IsAbs(c.Socket) || filepath.Clean(c.Socket) != c.Socket {
		return c, errors.New("invalid reset origin or socket")
	}
	b, e := os.ReadFile(os.Getenv("QUANTLAB_RESET_POLICY_FILE"))
	if e != nil {
		return c, e
	}
	var p struct {
		IDs     []int64 `json:"protected_ids"`
		Version int     `json:"version"`
		Sources string  `json:"sources_digest"`
	}
	if json.Unmarshal(b, &p) != nil || len(p.IDs) == 0 || p.IDs[0] != 1 {
		return c, errors.New("invalid reset policy")
	}
	if src, e := hex.DecodeString(p.Sources); p.Version != 1 || e != nil || len(src) != 32 {
		return c, errors.New("unverified policy sources")
	}
	for i, id := range p.IDs {
		if i > 0 && p.IDs[i-1] >= id {
			return c, errors.New("invalid protected set")
		}
	}
	// Verify locally visible sources on both services, independently of
	// the policy generator. SQL console targets are included at release.
	for _, key := range []string{"MCP_QUOTA_ADMIN_ID", "QUANTLAB_OPS_VIEWER_IDS", "QUANTLAB_GRAFANA_EDITOR_IDS"} {
		raw := os.Getenv(key)
		if raw == "" {
			continue
		}
		for _, part := range strings.Split(raw, ",") {
			id, e := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if e != nil || !slices.Contains(p.IDs, id) {
				return c, errors.New("administrator set does not match reset policy")
			}
		}
	}
	c.ProtectedIDs = p.IDs
	d := sha256.Sum256(b)
	c.Digest = hex.EncodeToString(d[:])
	return c, nil
}

var fields = map[string]string{"access": "", "lookup": "email", "issue": "email target_id proof proof_until previous_id verified method reason admin_password", "revoke": "target_id issue_id", "inspect": "token", "complete": "token password confirmation"}

func Operation(path string) (string, bool) {
	for op := range fields {
		prefix := Admin
		if op == "inspect" || op == "complete" {
			prefix = Public
		}
		if path == prefix+op {
			return op, true
		}
	}
	return "", false
}
func Read(r *http.Request, op string) ([]byte, bool) {
	b, e := io.ReadAll(io.LimitReader(r.Body, 8193))
	if e != nil || len(b) > 8192 || !utf8.Valid(b) || !json.Valid(b) {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	v, e := dec.Token()
	if e != nil || v != json.Delim('{') {
		return nil, false
	}
	required := map[string]bool{}
	for _, k := range strings.Fields(fields[op]) {
		required[k] = true
	}
	for dec.More() {
		k, e := dec.Token()
		name, ok := k.(string)
		if !ok || e != nil || !required[name] {
			return nil, false
		}
		delete(required, name)
		var val any
		if dec.Decode(&val) != nil {
			return nil, false
		}
		switch name {
		case "verified":
			if _, ok := val.(bool); !ok {
				return nil, false
			}
		default:
			if _, ok := val.(string); !ok && !(name == "previous_id" && val == nil) {
				return nil, false
			}
		}
	}
	return b, len(required) == 0
}
func Reply(w http.ResponseWriter, id string, code int, reason string, data any, wait int) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Request-Id", id)
	out := map[string]any{"request_id": id}
	if code == 200 {
		out["code"] = 0
		out["data"] = data
	} else {
		out["code"] = code
		out["reason"] = reason
		out["message"] = "操作未完成，请核对后再试"
		if wait > 0 {
			out["retry_after"] = wait
		}
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(out)
}
