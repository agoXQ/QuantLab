package marketingest

import (
	"context"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"time"
)

// BaoClose is a separate projection in the daily snapshot namespace.
// Never copy amount or other unverified fields from a historical bar.
const BaoClose = "bao_index_close"

func validateBao(source string, d time.Time, at *time.Time, rows []map[string]any) error {
	if source != DailySource || len(rows) != 2 || at == nil || at.Before(DecisionCutoff(d, nil, false)) {
		return errors.New("invalid close publication")
	}
	for i, code := range []string{"000001.SH", "000300.SH"} {
		row := rows[i]
		v, ok := row["close"].(float64)
		if !ok || v <= 0 || math.IsInf(v, 0) || math.IsNaN(v) || row["ts_code"] != code || len(row) != 2 {
			return errors.New("invalid close projection")
		}
	}
	return nil
}

type ArchiveClose struct {
	Symbol, Digest string
	Close          float64
	Dao, Bao, Sina *float64
}

// SaveArchiveClose requires an independently checked trading session. The
// single-source exception covers only the early Shanghai archive.
func (s *Store) SaveArchiveClose(ctx context.Context, day time.Time, quotes []ArchiveClose) error {
	if len(quotes) == 0 || len(quotes) > 2 || (len(quotes) == 2 && quotes[0].Symbol == quotes[1].Symbol) {
		return errors.New("invalid archive scope")
	}
	var problems []error
	for _, q := range quotes {
		if err := s.saveIndexClose(ctx, day, q); err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

const (
	ShanghaiClose = BaoClose + "/000001.SH"
	CSI300Close   = BaoClose + "/000300.SH"
)

func (s *Store) saveIndexClose(ctx context.Context, day time.Time, q ArchiveClose) error {
	digest, e := hex.DecodeString(q.Digest)
	if e != nil || len(digest) != 32 || day.Format(time.DateOnly) < "2020-01-02" || (q.Symbol != "sh.000001" && q.Symbol != "sh.000300") {
		return errors.New("invalid archive identity")
	}
	if q.Dao != nil && *q.Dao != q.Close {
		return errors.New("index source conflict")
	}
	if q.Symbol == "sh.000300" && day.Format(time.DateOnly) <= "2025-06-20" {
		if q.Bao == nil || q.Sina == nil || *q.Bao != q.Close || *q.Sina != q.Close {
			return errors.New("missing or conflicting index pair")
		}
	} else if q.Dao == nil && day.Format(time.DateOnly) >= "2021-01-04" {
		return errors.New("missing independent close")
	}
	code := q.Symbol[3:] + ".SH"
	return s.SaveWithVisibility(ctx, BaoClose+"/"+code, day, DecisionCutoff(day, nil, false), []map[string]any{{"ts_code": code, "close": q.Close, "digest": q.Digest}})
}

// SaveSession accepts only completed, paginated open sessions from market-backfill.
// A trade date is insufficient for adjustments, limits, share changes or disclosures.
func (s *Store) SaveSession(ctx context.Context, dataset string, d time.Time, rows []map[string]any) error {
	if s.source != DailySource {
		return s.Save(ctx, dataset, d, rows)
	}
	switch dataset {
	case "daily", "tdx_daily", "sw_daily": // original daily measurements
	case "szse_margin_name", "bak_daily_name", "bak_basic", "tdx_index", "tdx_member": // snapshots, never carried to a later session
	default:
		if companyDataset.MatchString(dataset) {
			return s.SaveDisclosure(ctx, dataset, d, rows)
		}
		return s.Save(ctx, dataset, d, rows)
	}
	seen := map[[2]string]bool{}
	for _, row := range rows {
		code, _ := row["ts_code"].(string)
		member := ""
		if dataset == "tdx_member" {
			member, _ = row["con_code"].(string)
			if member == "" {
				return errors.New("missing board member")
			}
		}
		k := [2]string{code, member}
		if code == "" || seen[k] || row["trade_date"] != d.Format("20060102") {
			return errors.New("duplicate or mismatched session row")
		}
		seen[k] = true
		switch dataset {
		case "szse_margin_name", "bak_daily_name", "bak_basic":
			fields := 3
			if dataset == "szse_margin_name" {
				// Only the dated SZSE security identity, never margin balances.
				fields = 4
				hash, _ := row["digest"].(string)
				b, err := hex.DecodeString(hash)
				if err != nil || len(b) != 32 || !strings.HasSuffix(code, ".SZ") || hash != rows[0]["digest"] {
					return errors.New("invalid SZSE name archive")
				}
			}
			name, ok := row["name"].(string)
			if !ok || strings.TrimSpace(name) == "" || len(row) != fields || !companyDataset.MatchString("fina_mainbz/"+code) {
				return errors.New("invalid historical name projection")
			}
		case "tdx_index":
			n, ok := row["idx_count"].(float64)
			if !ok || n < 0 || math.Trunc(n) != n || row["name"] == nil || row["idx_type"] == nil {
				return errors.New("incomplete board state")
			}
		case "tdx_member":
		default:
			close, ok := row["close"].(float64)
			if !ok || !(close > 0) || math.IsInf(close, 0) {
				return errors.New("invalid session close")
			}
		}
	}
	if dataset == "tdx_member" {
		if err := s.VerifyBoardCounts(ctx, d, rows); err != nil {
			return err
		}
	}
	_, fingerprint, err := revisionPayload(rows)
	if err != nil {
		return err
	}
	var changed bool
	var now time.Time
	if err := s.lock.QueryRowContext(ctx, `select exists(select from market_ingest.daily_revision where source=$1 and dataset=$2 and trade_date=$3
 and (fingerprint<>$4 or withdrawn or revision_scope<>'full' or field_version<>$5 or visible_at<>observed_at)),clock_timestamp()`, s.source, dataset, d.Format(time.DateOnly), fingerprint, fieldVersion(dataset)).Scan(&changed, &now); err != nil {
		return err
	}
	// Replacements without their own evidence stay at observation. A live
	// validated feed can also be observed before the conservative end of day.
	at := DecisionCutoff(d, nil, false)
	if changed || now.Before(at) {
		return s.Save(ctx, dataset, d, rows)
	}
	return s.SaveWithVisibility(ctx, dataset, d, at, rows)
}
