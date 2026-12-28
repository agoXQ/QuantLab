//go:build sql_console_stack

package main

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
)

// Compiled as a test binary only. The harness uses no host ports, mounts only
// its disposable socket and certificate, and never accepts a supplied JWT.
func TestSQLDeployment(t *testing.T) {
	phase := os.Getenv("QL_SQL_LAB_PHASE")
	if phase == "peer" {
		// The fixture intentionally shares the socket GID but has another UID.
		conn, err := net.DialTimeout("unix", "/run/quantlab-sql/console.sock", time.Second)
		if err != nil {
			t.Fatal("socket group cannot connect")
		}
		defer conn.Close()
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{Dial: func(_, _ string) (net.Conn, error) { return conn, nil }}}
		response, err := client.Post("http://sql-console/access", "application/json", bytes.NewBufferString("{}"))
		if err == nil {
			response.Body.Close()
			t.Fatalf("untrusted UID reached HTTP layer: %d", response.StatusCode)
		}
		return
	}
	if phase == "" {
		t.Fatal("run via the isolated deployment harness")
	}
	key := make([]byte, 48)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	signer := token.MustNewJWTIssuer(token.Config{Secret: base64.StdEncoding.EncodeToString(key)})
	router, _ := gatewayHTTP(&svc.ServiceContext{TokenVerifier: signer, User: &sqlUsers{}})
	listener, err := net.Listen("tcp", "127.0.0.1:8000")
	if err != nil {
		t.Fatal(err)
	}
	gateway := &http.Server{Handler: router}
	go gateway.Serve(listener)
	defer gateway.Close()
	cert, err := os.ReadFile("/lab/ca.crt")
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(cert) {
		t.Fatal("invalid lab certificate")
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	const origin = "https://127.0.0.1:8443"
	var session string
	actor := int64(1)
	if phase == "reader" {
		actor = 2
	}
	jwt := sqlToken(t, signer, actor)
	type data = map[string]any
	call := func(op string, body data, status int) data {
		t.Helper()
		b, _ := json.Marshal(body)
		req, err := http.NewRequest("POST", origin+sqlURL+op, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("Authorization", "Bearer "+jwt)
		req.Header.Set("X-QuantLab-Control", "1")
		req.Header.Set("Content-Type", "application/json")
		if session != "" {
			req.Header.Set("X-SQL-Session", session)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		buf, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		var env struct {
			Reason string `json:"reason"`
			Data   data   `json:"data"`
		}
		if status >= 400 && bytes.Contains(buf, []byte(marker)) {
			t.Fatal("error returned a sensitive value")
		}
		if json.Unmarshal(buf, &env) != nil || res.StatusCode != status || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("phase=%s op=%s HTTP=%d reason=%s expected=%d", phase, op, res.StatusCode, env.Reason, status)
		}
		if phase == "write" && op == "confirm" && status == 409 && env.Reason != "CONSTRAINT" {
			t.Fatal("expected database constraint failure")
		}
		return env.Data
	}
	if phase == "offline" {
		call("access", data{}, 503)
		return
	}
	if phase == "disabled" {
		for _, address := range []string{"http://127.0.0.1" + sqlURL + "query", origin + sqlURL + "query?sql=" + marker} {
			rejection, err := client.Post(address, "application/json", bytes.NewBufferString("{}"))
			if err != nil {
				t.Fatal("cannot check proxy refusal")
			}
			rejection.Body.Close()
			if rejection.StatusCode != 403 || rejection.Header.Get("Cache-Control") != "no-store" || rejection.Header.Get("X-Request-Id") != "" {
				t.Fatal("unsafe request reached the gateway")
			}
		}
		if call("access", data{}, 200)["enabled"] != false {
			t.Fatal("disabled gateway enabled SQL")
		}
		call("confirm", data{}, 403)
		health, err := client.Get(origin + "/healthz")
		if err != nil {
			t.Fatal(err)
		}
		defer health.Body.Close()
		if health.StatusCode != 200 {
			t.Fatal("legacy health failed")
		}
		return
	}
	if call("access", data{}, 200)["enabled"] != true {
		t.Fatal("no access")
	}
	session = call("open", data{}, 200)["session"].(string)
	query := func(sql string) data { return data{"sql": sql, "targetId": "demo"} }
	sql := "UPDATE public.demo_note SET note='" + marker + "' WHERE id=42"
	if phase == "closed" || phase == "reader" {
		call("preview", query(sql), 403)
		call("query", query("SELECT id FROM public.demo_note WHERE id=42"), 200)
		return
	}
	if phase == "revoked" {
		call("status", data{"operationId": os.Getenv("QL_SQL_LAB_OPERATION")}, 403)
		items := call("history", data{}, 200)["items"].([]any)
		for _, row := range items {
			if row.(data)["operationId"] == os.Getenv("QL_SQL_LAB_OPERATION") {
				t.Fatal("revoked join still visible")
			}
		}
		return
	}
	joined := call("query", query("SELECT n.id, l.tag FROM public.demo_note n JOIN public.labels l ON n.id = l.note_id WHERE n.id=42"), 200)
	t.Logf("joined_operation=%s", joined["operationId"])
	op := call("preview", query(sql), 200)
	call("cancel", data{"operationId": op["operationId"]}, 200)
	submit := func(text string, status int) {
		t.Helper()
		body := query(text)
		p := call("preview", body, 200)
		body["operationId"] = p["operationId"]
		body["confirmation"] = p["confirmation"]
		answer := call("confirm", body, status)
		if status == 200 && answer["state"] != "COMMITTED" {
			t.Fatal("expected committed")
		}
	}
	submit(sql, 200)
	rows := call("query", query("SELECT note FROM public.demo_note WHERE note='"+marker+"'"), 200)["rows"].([]any)
	if len(rows) != 1 || rows[0].([]any)[0] != marker {
		t.Fatal("write verification failed")
	}
	submit("UPDATE public.demo_note SET note='"+marker+"' WHERE id=44", 409)
	call("revoke", data{}, 200)
	call("query", query("SELECT id FROM public.demo_note"), 403)
}
