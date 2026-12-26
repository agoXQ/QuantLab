package frozen

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// One anonymous file serves every 31-day bucket. Each page carries a link
// to the previous page in its bucket, so the index stays bounded by dates.
type bucket struct {
	buf  []byte
	rows uint32
	head int64
}

type daySpool struct {
	file        *os.File
	first, last int // PostgreSQL day numbers relative to 2000-01-01
	codes       []string
	id          map[string]uint32
	buckets     []bucket
	size        int64
	pageSize    int
}

func temporary() (*os.File, error) {
	f, e := os.CreateTemp("", "ql-replay-*")
	if e != nil {
		return nil, e
	}
	if e = os.Remove(f.Name()); e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}

func newDaySpool(codes []string, end string) (*daySpool, error) {
	d, e := time.Parse(time.DateOnly, end)
	if e != nil {
		return nil, e
	}
	s := &daySpool{last: int(d.Unix()/86400) - 10957, codes: slices.Clone(codes), id: make(map[string]uint32, len(codes))}
	for i, c := range codes {
		s.id[c] = uint32(i)
	}
	s.file, e = temporary()
	if e != nil {
		return nil, e
	}
	return s, nil
}

func (s *daySpool) BeginDays(first string) error {
	d, e := time.Parse(time.DateOnly, first)
	if e != nil {
		return e
	}
	s.first = int(d.Unix()/86400) - 10957
	if s.first > s.last {
		return corrupt
	}
	s.buckets = make([]bucket, (s.last-s.first)/31+1)
	s.pageSize = min(64<<10, max(1024, (2<<20)/len(s.buckets)))
	return nil
}

func (s *daySpool) StoreDay(code string, day int, fields string) error {
	id, ok := s.id[code]
	if !ok || day < s.first || day > s.last || len(fields) > 65535 {
		return corrupt
	}
	rel := day - s.first
	b := &s.buckets[rel/31]
	if b.buf == nil {
		b.buf = make([]byte, 0, s.pageSize+1024)
	}
	b.buf = binary.LittleEndian.AppendUint32(b.buf, id)
	b.buf = append(b.buf, byte(rel%31))
	b.buf = binary.LittleEndian.AppendUint16(b.buf, uint16(len(fields)))
	b.buf = append(b.buf, fields...)
	b.rows++
	if len(b.buf) >= s.pageSize {
		return s.flush(b)
	}
	return nil
}

func (s *daySpool) flush(b *bucket) error {
	if b.rows == 0 {
		return nil
	}
	// Fixed trailer lets the reader walk pages backwards from the end offset.
	b.buf = binary.LittleEndian.AppendUint64(b.buf, uint64(b.head))
	b.buf = binary.LittleEndian.AppendUint32(b.buf, b.rows)
	b.buf = binary.LittleEndian.AppendUint32(b.buf, uint32(len(b.buf)+4))
	hash := sha256.Sum256(b.buf)
	b.buf = append(b.buf, hash[:]...)
	n, e := s.file.Write(b.buf)
	if e != nil {
		return e
	}
	s.size += int64(n)
	b.head = s.size
	b.buf = b.buf[:0]
	b.rows = 0
	return nil
}

func (s *daySpool) finish() error {
	for i := range s.buckets {
		if err := s.flush(&s.buckets[i]); err != nil {
			return err
		}
		s.buckets[i].buf = nil
	}
	return nil
}

func (s *daySpool) read(ctx context.Context, i int, visit func(string, int, string) error) error {
	var trailer [4 + sha256.Size]byte
	var data []byte
	for end := s.buckets[i].head; end != 0; {
		if e := ctx.Err(); e != nil {
			return e
		}
		if _, e := s.file.ReadAt(trailer[:], end-int64(len(trailer))); e != nil {
			return e
		}
		size := int(binary.LittleEndian.Uint32(trailer[:]))
		start := end - int64(size+sha256.Size)
		if size < 16 || size > s.pageSize+65536+32 || start < 0 {
			return corrupt
		}
		if cap(data) < size {
			data = make([]byte, size)
		}
		data = data[:size]
		if _, e := s.file.ReadAt(data, start); e != nil {
			return e
		}
		if sha256.Sum256(data) != [32]byte(trailer[4:]) {
			return corrupt
		}
		end = int64(binary.LittleEndian.Uint64(data[size-16:]))
		if end < 0 || end > start {
			return corrupt
		}
		rows := binary.LittleEndian.Uint32(data[size-8:])
		// A single immutable copy per page lets the parser borrow each numeric row.
		payload := data[:size-16]
		text := string(payload)
		for range rows {
			if len(payload) < 7 {
				return corrupt
			}
			id := binary.LittleEndian.Uint32(payload)
			day := int(payload[4])
			n := int(binary.LittleEndian.Uint16(payload[5:]))
			if int(id) >= len(s.codes) || day >= 31 || n > len(payload)-7 {
				return corrupt
			}
			if err := visit(s.codes[id], day, text[7:7+n]); err != nil {
				return err
			}
			payload = payload[7+n:]
			text = text[7+n:]
		}
		if len(payload) != 0 {
			return corrupt
		}
	}
	return nil
}

func (s *daySpool) OpeningPrices(ctx context.Context, visit func([]string, []int64, []string) error) error {
	return s.OpeningPricesBetween(ctx, s.first, s.last, visit)
}

// OpeningPricesBetween visits only the part of each disjoint bucket which
// may contribute to execution evidence. Build still reads the whole spool.
func (s *daySpool) OpeningPricesBetween(ctx context.Context, first, last int, visit func([]string, []int64, []string) error) error {
	if err := s.finish(); err != nil {
		return err
	}
	for i := range s.buckets {
		if err := ctx.Err(); err != nil {
			return err
		}
		replaymetrics.Add(ctx, "opening_buckets", 1)
		base := s.first + i*31
		if base+30 < first || base > last {
			replaymetrics.Add(ctx, "opening_skipped", 1)
			continue
		}
		var codes, prices []string
		var dates []int64
		err := s.read(ctx, i, func(c string, day int, line string) error {
			if base+day < first || base+day > last {
				return nil
			}
			price, _, ok := strings.Cut(line, ",")
			if !ok {
				return corrupt
			}
			codes = append(codes, c)
			dates = append(dates, int64(base+day))
			prices = append(prices, price)
			return nil
		})
		if err != nil {
			return err
		}
		if len(codes) > 0 {
			if err = visit(codes, dates, prices); err != nil {
				return err
			}
		}
	}
	return nil
}
