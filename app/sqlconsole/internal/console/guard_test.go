package console

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestCapacity(t *testing.T) {
	l := setup(t)
	s := l.open()
	target := l.s.targets["demo"]
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	a, e := target.ro.Conn(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	b, e := target.rw.Conn(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	want := call(l.s, "1", "catalog", s, `{"targetId":"demo"}`)
	if want.Code != 429 {
		t.Errorf("third connection was accepted: %d", want.Code)
	}
	l.api("revoke", s, object{}, 200)
}

func TestRevokedJoin(t *testing.T) {
	l := setup(t)
	s := l.open()
	q := l.api("query", s, SQL("select n.id,count(*) from demo_note n join labels l on n.id=l.note_id group by n.id"), 200)
	var role string
	if e := l.s.targets["demo"].ro.QueryRow("SELECT current_user").Scan(&role); e != nil {
		t.Fatal(e)
	}
	exec(t, l.db, "REVOKE SELECT ON labels FROM "+role+"; GRANT SELECT (id,tag) ON labels TO "+role)
	hist := l.api("history", s, object{}, 200)
	if len(hist["items"].([]any)) > 0 {
		t.Error("history exposed a revoked JOIN")
	}
	b, _ := json.Marshal(object{"operationId": q["operationId"]})
	if w := call(l.s, "1", "status", s, string(b)); w.Code != 403 {
		t.Errorf("status exposed a revoked JOIN: %d", w.Code)
	}
}

func TestPolicyInput(t *testing.T) {
	l := setup(t)
	for _, change := range []func(*Config){
		func(c *Config) { c.Origin = "https://test.local/path" },
		func(c *Config) { c.Targets[0].WriteFile = c.Targets[0].ReadFile },
		func(c *Config) { c.Targets[0].Admins = []string{"0"} },
		func(c *Config) { r := c.Targets[0].Tables[0]; c.Targets[0].Tables = append(c.Targets[0].Tables, r) },
		func(c *Config) { c.Targets[0].Tables[0].Read = []string{"password"} },
	} {
		b, _ := json.Marshal(l.s.cfg)
		var c Config
		_ = json.Unmarshal(b, &c)
		change(&c)
		s, e := Open(context.Background(), c)
		if e == nil {
			s.Close()
			t.Error("unsafe config accepted")
		}
	}
}
func TestDriftAndEpoch(t *testing.T) {
	l := setup(t)
	s := l.open()
	l.api("query", s, SQL("select id from masked"), 200)
	exec(t, l.db, "ALTER TABLE demo_note ALTER COLUMN note TYPE varchar(200)")
	x := l.api("catalog", s, object{"targetId": "demo"}, 200)
	for _, tab := range x["tables"].([]any) {
		if tab.(object)["table"] == "demo_note" {
			t.Error("unreviewed type drift accepted")
		}
	}
	c := l.s.cfg
	c.Revision++
	svc, e := Open(context.Background(), c)
	if e != nil {
		t.Fatal(e)
	}
	defer svc.Close()
	old, e := Open(context.Background(), l.s.cfg)
	if e == nil {
		old.Close()
		t.Error("old policy accepted")
	}
	if call(l.s, "1", "catalog", s, `{"targetId":"demo"}`).Code == 200 {
		t.Error("old process still admits operations")
	}
}
