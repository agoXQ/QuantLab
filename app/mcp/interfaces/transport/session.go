package transport

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const formPrefix = "qlf-"
const idleTimeout = 5 * time.Minute

// Keep interactive sessions bounded and isolated from JSON-only clients.
// The SDK owns the streams, cancellation and idle session termination.
type formSession struct {
	owner         int64
	grant, client string
	scopes        []string
	stopped       bool
	handler       http.Handler
	last          time.Time
}

func formCapable(c *mcp.ElicitationCapabilities) bool {
	return c != nil && (c.Form != nil || c.URL == nil)
}

func wantsForm(r *http.Request) (bool, error) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return false, err
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	var init struct {
		Method string `json:"method"`
		Params struct {
			Capabilities struct {
				Elicitation *mcp.ElicitationCapabilities `json:"elicitation"`
			} `json:"capabilities"`
		} `json:"params"`
	}
	return json.Unmarshal(data, &init) == nil && init.Method == "initialize" && formCapable(init.Params.Capabilities.Elicitation), nil
}

func sessions(c Config, fallback *mcp.Server) http.Handler {
	plain := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		if a, ok := r.Context().Value(verifiedKey{}).(Access); ok {
			return ResearchServer(c.access(r, a))
		}
		return fallback
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	var mu sync.Mutex
	pool := map[string]*formSession{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("Mcp-Session-Id")
		if len(r.Header.Values("Mcp-Session-Id")) > 1 {
			w.WriteHeader(400)
			return
		}
		a, ok := r.Context().Value(verifiedKey{}).(Access)
		eligible := ok && c.DialogEnabled && c.SaveEnabled && a.Principal.ConfirmationVersion == 1 && a.Store != nil && c.Strategy != nil && a.allows("research:guide") && slices.Contains(a.Granted, "strategy:write")
		if id == "" && eligible && r.Method == http.MethodPost {
			wants, e := wantsForm(r)
			if e != nil {
				w.WriteHeader(413)
				return
			}
			if !wants {
				plain.ServeHTTP(w, r)
				return
			}
		} else if !strings.HasPrefix(id, formPrefix) {
			if r.Method == http.MethodDelete {
				w.WriteHeader(405)
				return
			}
			plain.ServeHTTP(w, r)
			return
		}
		if !eligible {
			w.WriteHeader(404)
			return
		}
		// Every message, including a form answer, already passed AccountAuth.
		a = c.access(r, a)
		if !a.allows("research:guide", "strategy:write") {
			w.WriteHeader(403)
			return
		}
		now := time.Now()
		mu.Lock()
		entry := pool[id]
		if id == "" {
			count := 0
			for k, v := range pool {
				if now.Sub(v.last) > idleTimeout {
					delete(pool, k)
					continue
				}
				if v.owner == a.Owner {
					count++
				}
			}
			if len(pool) >= 1024 || count >= 16 {
				mu.Unlock()
				w.WriteHeader(429)
				return
			}
			id = formPrefix + rand.Text()
			a.Dialog = true
			entry = &formSession{owner: a.Owner, client: a.Principal.Client, grant: a.Principal.Grant, scopes: a.scopeList(), stopped: a.StopRuns}
			entry.handler = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
				return researchServer(a, &mcp.ServerOptions{GetSessionID: func() string { return id }})
			}, &mcp.StreamableHTTPOptions{SessionTimeout: idleTimeout})
			pool[id] = entry
		} else if entry == nil || now.Sub(entry.last) > idleTimeout {
			delete(pool, id)
			mu.Unlock()
			w.WriteHeader(404)
			return
		} else if entry.owner != a.Owner || entry.client != a.Principal.Client || entry.grant != a.Principal.Grant || !slices.Equal(entry.scopes, a.scopeList()) || entry.stopped != a.StopRuns {
			mu.Unlock()
			w.WriteHeader(403)
			return
		}
		entry.last = now
		if r.Method == http.MethodDelete {
			delete(pool, id)
		}
		mu.Unlock()
		entry.handler.ServeHTTP(w, r)
	})
}
