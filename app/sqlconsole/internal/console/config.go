package console

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
)

type Config struct {
	Enabled     bool     `json:"enabled"`
	Origin      string   `json:"origin"`
	GatewayUID  *uint32  `json:"gatewayUid"`
	ControlFile string   `json:"controlFile"`
	KeyFile     string   `json:"keyFile"`
	Revision    int64    `json:"revision"`
	Targets     []Target `json:"targets"`
}
type Target struct {
	ID           string   `json:"targetId"`
	Env          string   `json:"env"`
	Database     string   `json:"database"`
	Generation   int64    `json:"generation"`
	WriteEnabled bool     `json:"writeEnabled"`
	ReadFile     string   `json:"readFile"`
	WriteFile    string   `json:"writeFile"`
	Readers      []string `json:"readers"`
	Admins       []string `json:"admins"`
	DirectSQL    bool     `json:"directSql,omitempty"`
	Tables       []Rule   `json:"tables,omitempty"`
}
type Rule struct {
	Schema           string   `json:"schema"`
	Table            string   `json:"table"`
	Read             []string `json:"read"`
	Insert           []string `json:"insert"`
	Update           []string `json:"update"`
	Delete           bool     `json:"delete"`
	PrimaryKey       []string `json:"primaryKey"`
	StructureVersion string   `json:"structureVersion"`
}
type Service struct {
	active     sync.Map
	proofEpoch sync.Map // actor -> in-memory nonce, one per authorized actor
	onLocked   func(time.Duration)
	cfg        Config
	key        []byte
	ctl        *sql.DB
	targets    map[string]*target
	now        func() time.Time
}
type target struct {
	Target
	ro, rw         *sql.DB
	reader, writer string
}

var invalid = errors.New("invalid console configuration")

func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		return invalid
	}
	return nil
}
func connect(file string, q *quota) (*sql.DB, error) {
	data, e := os.ReadFile(file)
	if e != nil {
		return nil, invalid
	}
	dsn := strings.TrimSpace(string(data))
	if !strings.HasPrefix(dsn, "postgres://") {
		return nil, invalid
	}
	connector, e := pq.NewConnector(dsn)
	if e != nil {
		return nil, invalid
	}
	var db *sql.DB
	if q == nil {
		db = sql.OpenDB(connector)
		db.SetMaxOpenConns(2)
		db.SetMaxIdleConns(0)
	} else {
		db = sql.OpenDB(limitedConnector{connector, q, dsn})
		db.SetMaxIdleConns(1)
		db.SetConnMaxIdleTime(5 * time.Second)
		db.SetConnMaxLifetime(time.Minute)
		q.pools = append(q.pools, db)
	}
	return db, nil
}
func Open(ctx context.Context, c Config) (*Service, error) {
	if validate(c) != nil || !c.Enabled || c.Revision <= 0 || c.GatewayUID == nil || c.Origin == "" {
		return nil, invalid
	}
	key, err := os.ReadFile(c.KeyFile)
	if err != nil || len(key) < 32 {
		return nil, invalid
	}
	ctl, err := connect(c.ControlFile, nil)
	if err != nil {
		return nil, err
	}
	ctl.SetMaxIdleConns(2)
	s := &Service{cfg: c, key: key, ctl: ctl, targets: map[string]*target{}, now: time.Now}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	total := make(chan struct{}, 4)
	var quotas []*quota
	var pools []*sql.DB
	for _, t := range c.Targets {
		q := &quota{total: total, local: make(chan struct{}, 2)}
		quotas = append(quotas, q)
		if t.Generation <= 0 || t.ID == "" || t.Database == "" || t.Env == "" || s.targets[t.ID] != nil {
			return nil, invalid
		}
		rd, err := roleName(t.ReadFile)
		if err != nil {
			return nil, invalid
		}
		item := &target{Target: t, reader: rd}
		s.targets[t.ID] = item
		if item.ro, err = connect(t.ReadFile, q); err != nil {
			return nil, err
		}
		if t.WriteFile != "" {
			wr, err := roleName(t.WriteFile)
			if err != nil {
				return nil, invalid
			}
			if wr == rd {
				return nil, invalid
			}
			item.writer = wr
			if item.rw, err = connect(t.WriteFile, q); err != nil {
				return nil, err
			}
		}
		if t.WriteEnabled && item.rw == nil {
			return nil, invalid
		}
		pools = append(pools, q.pools...)
	}
	for _, q := range quotas {
		q.all = pools
	}
	if err = s.publish(ctx); err != nil {
		return nil, err
	}
	ok = true
	return s, nil
}
func (s *Service) Close() {
	for _, t := range s.targets {
		if t.ro != nil {
			t.ro.Close()
		}
		if t.rw != nil {
			t.rw.Close()
		}
	}
	s.ctl.Close()
}
func ReadConfig(path string) (Config, error) {
	var cfg Config
	b, e := os.ReadFile(path)
	if e != nil {
		return cfg, invalid
	}
	err := decode(b, &cfg)
	return cfg, err
}

func roleName(file string) (string, error) {
	b, e := os.ReadFile(file)
	if e != nil {
		return "", invalid
	}
	u, e := url.Parse(strings.TrimSpace(string(b)))
	if e != nil || u.User == nil || !ident.MatchString(u.User.Username()) || u.Query().Has("user") || u.Query().Has("options") {
		return "", invalid
	}
	return u.User.Username(), nil
}
