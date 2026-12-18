package replaydata

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

type RetiredQuote struct {
	Open, High, Low, Close, Amount float64
	Volume                         int64
	Status                         string
}
type RetiredMember struct {
	First, Last string
	Bars        map[string]RetiredQuote
}
type RetiredBook map[string]RetiredMember
type Retirement struct {
	SHA          string `json:"sha256"`
	Policy       string `json:"policy"`
	Supplemental int    `json:"supplemental_days"`
	Dual         int    `json:"dual_halts"`
	Single       int    `json:"single_halts"`
}
type loaded struct {
	b RetiredBook
	v string
}

var loadBook = loader("/srv/quantlab-data/retired-v1/retired.gz")
var loadBSE = loader("/srv/quantlab-data/retired-v4/retired.gz")
var loadWide = loader("/srv/quantlab-data/retired-v3/retired.gz")
var loadCorrections = loader("/srv/quantlab-data/retired-v2/retired.gz")

func loader(path string) func() (loaded, error) {
	return sync.OnceValues(func() (loaded, error) {
		raw, e := os.ReadFile(path)
		if e != nil {
			return loaded{}, e
		}
		b, v, e := decodeBook(raw)
		return loaded{b, v}, e
	})
}

func decodeBook(raw []byte) (RetiredBook, string, error) {
	z, e := gzip.NewReader(bytes.NewReader(raw))
	if e != nil {
		return nil, "", e
	}
	defer z.Close()
	b, e := io.ReadAll(io.LimitReader(z, 64<<20))
	if e != nil || len(b) >= 64<<20 {
		return nil, "", fmt.Errorf("invalid retired file")
	}
	var book RetiredBook
	if err := json.Unmarshal(b, &book); err != nil {
		return nil, "", err
	}
	for c, x := range book {
		_, startErr := time.Parse(time.DateOnly, x.First)
		_, endErr := time.Parse(time.DateOnly, x.Last)
		if len(c) != 6 || startErr != nil || x.Last != "" && (endErr != nil || x.First >= x.Last) {
			return nil, "", fmt.Errorf("invalid retired interval")
		}
		for d, q := range x.Bars {
			_, err := time.Parse(time.DateOnly, d)
			if err != nil || d < x.First || x.Last != "" && d >= x.Last || q.Low <= 0 || q.Low > min(q.Open, q.Close) || q.High < max(q.Open, q.Close) {
				return nil, "", fmt.Errorf("invalid retired price")
			}
			if q.Status == "trade" {
				if q.Volume <= 0 || q.Amount <= 0 {
					return nil, "", fmt.Errorf("invalid volume")
				}
			} else if (q.Status != "single" && q.Status != "dual") || q.Volume != 0 || q.Amount != 0 || q.Low != q.High {
				return nil, "", fmt.Errorf("invalid halt")
			}
		}
	}
	return book, fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}
func Retired(sha string) (RetiredBook, error) {
	if sha == "" {
		return nil, nil
	}
	read := loadBSE
	if sha == "7f6956ace1d3f00ca55d60e107070a8f81ee67a6f0093c57a761a1be544557ae" {
		read = loadWide
	}
	expected := 1607
	if sha == "8c077ac9c853efe5be9fd4760799204cc2750837501b9aa212471d404cd1158b" || legacyBook(sha) {
		read = loadCorrections
		expected = 206
	}
	if legacyBook(sha) {
		read = loadBook
	}
	x, e := read()
	b, v := x.b, x.v
	if e != nil {
		return nil, e
	}
	if v != sha || len(b) != expected {
		return nil, fmt.Errorf("retired evidence changed")
	}
	return b, nil
}
func quality(used, requested int) int {
	if used < 0 || requested <= 0 || used > requested {
		return 0
	}
	return int(100 * float64(used) / float64(requested))
}
func (r *Retirement) Quality(used, requested int) map[string]any {
	return map[string]any{"supplement_halt_dual_pct": quality(r.Dual, r.Dual+r.Single), "supplement_halt_days": r.Dual + r.Single, "excluded_count": max(0, requested-used), "sample_coverage_score": quality(used, requested), "basis": "有效证券数/请求证券数，百分制向下取整。非收益可信概率。", "warning": "退市生效后持仓零回收压力假设，非实际结算。含单源行情，原价回测，因子仅供核验。", "retirement": r}
}

func legacyBook(sha string) bool {
	return sha == "e28fdf54ecb0a674d19b2e5cfb337881ef64beecf158f96416fa5c901cc10622"
}
