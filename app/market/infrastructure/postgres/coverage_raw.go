package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
)

// Keep the status expression identical to packedCoverage. The proven
// int8 and bounded numeric columns have delimiter-free text output, with
// a null represented by an empty field in the equivalent PostgreSQL row.
const coverageRawSQL = `
 SELECT b.stock_code,(b.trade_date-date '2000-01-01')::text,` + coverageStatus + `,
   b.open_price::text,b.high_price::text,b.low_price::text,b.close_price::text,
   b.volume::text,b.amount::text,b.adj_factor::text
 FROM market_bar b WHERE b.trade_date BETWEEN $2::date AND $3::date
 AND b.period='day' AND b.data_version=$4 AND b.stock_code=ANY($1::text[])`

type coverageFields [10]sql.RawBytes

// Each cell is a fixed-size slot, addressed by stock ordinal and calendar
// day. A zero length means absent. Copy everything before Rows.Next.
func (w *coverageWorkspace) store(fields *coverageFields) error {
	stock, ok := w.index[string(fields[0])]
	day, err := strconv.Atoi(string(fields[1]))
	if !ok || err != nil || day < w.first || day >= w.first+w.days {
		return fmt.Errorf("unexpected raw coverage coordinate")
	}
	start := (stock*w.days + day - w.first) * coverageSlot
	cell := w.data[start : start+coverageSlot : start+coverageSlot]
	if cell[0] != 0 {
		return fmt.Errorf("duplicate raw coverage coordinate")
	}
	// Day separator, 6 commas and closing parenthesis.
	n := 8
	for _, v := range fields[1:] {
		if len(v) > coveragePackedWidth-n {
			return fmt.Errorf("oversized raw coverage row")
		}
		n += len(v)
	}
	if len(fields[2]) < 3 || fields[2][len(fields[2])-3] != '|' {
		return fmt.Errorf("invalid raw coverage status")
	}
	cell[0] = byte(n)
	row := append(cell[1:1], fields[1]...)
	row = append(row, '|')
	row = append(row, fields[2]...)
	for i, v := range fields[3:] {
		if i != 0 {
			row = append(row, ',')
		}
		row = append(row, v...)
	}
	row = append(row, ')')
	if len(row) != n {
		return fmt.Errorf("raw coverage length mismatch")
	}
	return nil
}

// Compact in the consumed region of the same arena, in ascending date
// order. The immutable string copied for the reducer lasts for one stock.
func (w *coverageWorkspace) packed(i int) string {
	stride := w.days * coverageSlot
	stock := w.data[i*stride : (i+1)*stride : (i+1)*stride]
	result := stock[:0]
	for offset := 0; offset < len(stock); offset += coverageSlot {
		if n := int(stock[offset]); n > 0 {
			if len(result) > 0 {
				result = append(result, ';')
			}
			result = append(result, stock[offset+1:offset+1+n]...)
		}
	}
	return string(result)
}

func (f *coverageFold) readRaw(ctx context.Context, tx *sql.Tx, codes []string, meta []coverageMeta, w *coverageWorkspace) error {
	clear(w.index)
	for i, code := range codes {
		w.index[code] = i
	}
	clear(w.data[:len(codes)*w.days*coverageSlot])
	rows, err := f.queryBatch(ctx, tx, coverageRawSQL, codes)
	if err != nil {
		return err
	}
	defer rows.Close()
	var fields coverageFields
	var dest [len(fields)]any
	for i := range fields {
		dest[i] = &fields[i]
	}
	// Count successfully scanned rows even if a later cursor or spool write
	// fails. The reducer also counts cells, so replace that count, never add it.
	scanned := f.sourceRows
	defer func() { f.sourceRows = scanned }()
	for rows.Next() {
		if err = rows.Scan(dest[:]...); err != nil {
			return err
		}
		scanned++
		for _, v := range fields {
			f.fieldBytes += int64(len(v))
		}
		if err = w.store(&fields); err != nil {
			return err
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for i, p := range meta {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = f.consume(ctx, p, w.packed(i)); err != nil {
			return err
		}
	}
	return nil
}
