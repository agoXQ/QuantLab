package postgres

import (
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"testing"
)

func TestPackedLimit(t *testing.T) {
	raw := []byte("600000\x00\x00\x04\xd3\x00\x00\x03\x20")
	d := &dailyLimits{revision: -20200102, packed: raw, allowed: map[string]bool{"600000": true}}
	b := limitBook{"2020-01-02": d}
	o := &replaydata.Opening{}
	b.observe(o, "2020-01-02", "600000", "12.3500", "")
	b.observe(o, "2020-01-02", "600000", "8.00", "")
	b.observe(o, "2020-01-02", "600001", "9", "")
	b.observe(o, "2020-01-02", "600000", "13", "")
	if o.Up != 1 || o.Down != 1 || o.Unknown != 2 {
		t.Fatalf("%+v", o)
	}
}
func TestPackPriority(t *testing.T) {
	raw := []byte("2020-01-02\x00\x00\x00\x01600000\x00\x00\x04\xd3\x00\x00\x03\x20")
	day := "2020-01-02"
	book := limitBook{}
	merge := func(data []byte, withdrawn bool) error {
		return mergePack(data, book, map[string]bool{day: withdrawn}, map[string]bool{"600000": true}, day, day)
	}
	if merge(raw, true) != nil || len(book) != 0 {
		t.Fatal("withdrawal")
	}
	if merge(raw[:len(raw)-1], false) == nil {
		t.Fatal("truncated")
	}
	book[day] = &dailyLimits{revision: 33}
	if merge(raw, false) != nil || book[day].revision != 33 {
		t.Fatal("overwrote primary")
	}
	delete(book, day)
	if merge(raw, false) != nil || book[day].revision != -20200102 {
		t.Fatal("missing supplement")
	}
}
