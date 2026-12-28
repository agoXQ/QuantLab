// Validate synthetic probe output only. Outside timing. No retained market data.
package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

type Bar struct {
	OpeningLimit int  `json:"opening_limit,omitempty"`
	Halted       bool `json:"halted,omitempty"`
	// Historical observations supplied with the same frozen security-day.
	Industry   string    `json:"industry,omitempty"`
	PreClose   float64   `json:"pre_close,omitempty"`
	UpperLimit float64   `json:"upper_limit,omitempty"`
	LimitKnown bool      `json:"limit_known,omitempty"`
	StockCode  string    `json:"stock_code"`
	TradeDate  time.Time `json:"trade_date"`
	Open       float64   `json:"open"`
	High       float64   `json:"high"`
	Low        float64   `json:"low"`
	Close      float64   `json:"close"`
	Volume     int64     `json:"volume"`
	Amount     float64   `json:"amount"`
}

func restore(b []Bar) string {
	if len(b) < 2 {
		return "ok"
	}
	cmp := func(a, b Bar) int { return a.TradeDate.Compare(b.TradeDate) }
	if slices.IsSortedFunc(b, cmp) {
		return "ok"
	}
	if slices.IsSortedFunc(b, func(a, b Bar) int { return cmp(b, a) }) {
		slices.Reverse(b)
		return "rev"
	}
	slices.SortFunc(b, cmp)
	return "sort"
}
func check(ok bool) {
	if !ok {
		panic("invalid synthetic output")
	}
}
func main() {
	name := os.Args[1]
	daily := !strings.HasPrefix(name, "pre")
	meta := sha256.New()
	body := sha256.New()
	var n, nc, moves, size, chunks int
	var last string
	batches := make(map[string][]Bar)
	stats := map[string]int{}
	var elapsed time.Duration
	var rows []string
	var entries = make(map[string][]string)
	flush := func() {
		if last == "" {
			return
		}
		check(len(rows) == 1364)
		sort.Strings(rows)
		body.Write([]byte(last + "\t" + strings.Join(rows, ";") + "\n"))
		n += len(rows)
		rows = rows[:0]
	}
	batch := func() {
		codes := make([]string, 0, len(entries))
		for k := range entries {
			codes = append(codes, k)
		}
		sort.Strings(codes)
		start := time.Now()
		for _, s := range codes {
			stats[restore(batches[s])]++
		}
		elapsed += time.Since(start)

		for _, k := range codes {
			vals := entries[k]
			if !sort.StringsAreSorted(vals) {
				moves++
				sort.Strings(vals)
			}
			for j, v := range vals {
				check(batches[k][j].TradeDate.Format(time.DateOnly) == v[:10])
				body.Write([]byte(k + "\t" + v + "\n"))
				n++
			}
		}
		clear(entries)
		clear(batches)
		chunks++
	}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 2<<20)
	for sc.Scan() {
		if string(sc.Bytes()) == "break" {
			if daily {
				batch()
			} else if name == "preU" && len(entries) > 0 {
				ks := make([]string, 0, len(entries))
				for k := range entries {
					ks = append(ks, k)
				}
				sort.Strings(ks)
				for _, k := range ks {
					check(last < k)
					last = k
					rows = entries[k]
					flush()
				}
				clear(entries)
				rows = nil
				last = ""
			}
			continue
		}
		size += len(sc.Bytes()) + 1
		f := strings.Split(sc.Text(), "\t")
		k := f[0]
		check(len(k) == 6)
		if !daily {
			if len(f) == 6 || len(f) == 7 {
				nc++
				v, err := strconv.Atoi(k)
				check(err == nil && v == nc)
				meta.Write([]byte(strings.Join(f[:6], "\t") + "\n"))
				if len(f) == 6 {
					check(name == "preR" || name == "preF" || name == "preU")
					continue
				}
				flush()
				last = k
				rows = strings.Split(f[6], ";")
			} else {
				check((name == "preR" || name == "preF" || name == "preU") && len(f) == 9)
				if name == "preU" {
					entries[k] = append(entries[k], f[1]+"||00"+strings.Join(f[2:], ",")+")")
					continue
				}
				if k != last {
					flush()
					last = k
				}
				rows = append(rows, f[1]+"||00"+strings.Join(f[2:], ",")+")")
			}
		} else {
			check(f[len(f)-1] == "t")
			date, err := time.Parse(time.DateOnly, f[1])
			check(err == nil)
			if batches[k] == nil {
				batches[k] = make([]Bar, 0, 60)
			}
			batches[k] = append(batches[k], Bar{StockCode: k, TradeDate: date, Volume: 1000000})
			if len(f) == 12 {
				check(f[2] == "day" && f[9] == "1.000000" && f[10] == "price-test")
				entries[k] = append(entries[k], f[1]+"\t"+strings.Join(f[3:9], "\t"))
			} else {
				check(len(f) == 9)
				entries[k] = append(entries[k], strings.Join(f[1:8], "\t"))
			}
		}
	}
	if sc.Err() != nil {
		panic(sc.Err())
	}
	if daily {
		check(len(entries) == 0 && n == 6520000)
		if !strings.Contains(name, "U") {
			check(moves == 0)
		}
	} else {
		flush()
		check(nc == 5000 && n == 6820000)
	}
	fmt.Printf("%s %d %d %d %d %d %d %d %d %x %x\n", name, n, size, moves, chunks, elapsed.Microseconds(), stats["rev"], stats["sort"], unsafe.Sizeof(Bar{}), meta.Sum(nil), body.Sum(nil))
}
