package worker

import (
	"context"
	q "github.com/agoXQ/QuantLab/app/backtest/domain/queue"
	mem "github.com/agoXQ/QuantLab/app/backtest/infrastructure/queue/memory"
	"gopkg.in/yaml.v3"
	"os"
	"testing"
	"time"
)

type barrier struct {
	started chan int64
	release chan struct{}
}

func (b barrier) RunQueued(c context.Context, id int64) error {
	if id != 42 {
		defer q.Claimed(c)()
	}
	b.started <- id
	select {
	case <-c.Done():
	case <-b.release:
	}
	return nil
}
func TestConfiguredWorkerLimit(t *testing.T) {
	raw, e := os.ReadFile("../../etc/backtest.yaml")
	if e != nil {
		t.Fatal(e)
	}
	var cfg struct {
		Queue struct {
			Workers int `yaml:"Workers"`
			Buffer  int `yaml:"Buffer"`
			Timeout int `yaml:"JobTimeoutSeconds"`
		} `yaml:"Queue"`
	}
	if e = yaml.Unmarshal(raw, &cfg); e != nil {
		t.Fatal(e)
	}
	if cfg.Queue.Workers != 2 || cfg.Queue.Buffer != 256 || cfg.Queue.Timeout != 600 {
		t.Fatalf("config=%+v", cfg)
	}
	for _, n := range []int{cfg.Queue.Workers, 1, 3} {
		a := mem.New(8)
		b := barrier{make(chan int64, 4), make(chan struct{}, 4)}
		p := New(a, b, Config{Workers: n})
		p.Start(t.Context())
		defer p.Stop()
		for i := int64(1); i <= 4; i++ {
			if e := a.Enqueue(t.Context(), q.Job{ID: i}); e != nil {
				t.Fatal(e)
			}
		}
		seen := map[int64]bool{}
		for i := 0; i < 4; i++ {
			if i >= n {
				select {
				case <-b.started:
					t.Fatal("exceeded slots")
				case <-time.After(30 * time.Millisecond):
				}
				b.release <- struct{}{}
			}
			select {
			case id := <-b.started:
				if seen[id] {
					t.Fatal("duplicate")
				}
				seen[id] = true
				if i == n-1 {
					if os.Getenv("QL_SUSTAIN_SLOTS") == "1" && n == cfg.Queue.Workers {
						time.Sleep(31 * time.Second)
					}
					if cfg, active := p.Slots(); cfg != n || int(active) != n {
						t.Fatalf("wrong heartbeat %d/%d", active, cfg)
					}
				}
			case <-time.After(time.Second):
				t.Fatal("starved")
			}
		}
		p.Stop()
	}
}

// A delivery that has not passed ClaimRun consumes no active claim.
func TestUnclaimedNotification(t *testing.T) {
	a := mem.New(2)
	b := barrier{make(chan int64, 1), make(chan struct{})}
	p := New(a, b, Config{Workers: 3})
	p.Start(t.Context())
	defer p.Stop()
	if e := a.Enqueue(t.Context(), q.Job{ID: 42}); e != nil {
		t.Fatal(e)
	}
	<-b.started
	if n, active := p.Slots(); n != 3 || active != 0 {
		t.Fatalf("duplicate delivery inflated active slots: %d/%d", active, n)
	}
}
