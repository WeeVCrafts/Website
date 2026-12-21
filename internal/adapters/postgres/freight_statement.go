package postgres

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/wecratfs/commerce/internal/observability"
	"github.com/wecratfs/commerce/internal/ports"
)

var inrAmount = regexp.MustCompile(`^[0-9]{1,7}(\.[0-9]{1,2})?$`)

type statementLine struct {
	row   int
	entry ports.MarketplaceCommand
}

func parseStatement(raw string) ([]statementLine, int, error) {
	if len(raw) > 256<<10 {
		return nil, 0, ports.ErrShippingInput
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(raw, "\ufeff")))
	reader.FieldsPerRecord = 4
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		return nil, 1, ports.ErrShippingInput
	}
	columns := map[string]int{}
	for i, h := range header {
		columns[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, name := range []string{"awb", "reference", "kind", "amount_inr"} {
		if _, ok := columns[name]; !ok {
			return nil, 1, ports.ErrShippingInput
		}
	}
	var lines []statementLine
	seen := map[string]bool{}
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, len(lines) + 2, ports.ErrShippingInput
		}
		row, _ := reader.FieldPos(0)
		get := func(key string) string { return strings.TrimSpace(record[columns[key]]) }
		c := ports.MarketplaceCommand{Action: "record_freight", Key: get("reference"), Tracking: get("awb"), Kind: strings.ToLower(get("kind"))}
		amount := get("amount_inr")
		if len(lines) >= 500 || seen[c.Key] || !inrAmount.MatchString(amount) || !validFreightKey.MatchString(c.Key) || !validFreightKey.MatchString(c.Tracking) || !slices.Contains([]string{"invoice", "rto", "weight", "credit"}, c.Kind) {
			return nil, row, ports.ErrShippingInput
		}
		whole, fraction, _ := strings.Cut(amount, ".")
		c.FreightCents, _ = strconv.ParseInt(whole+(fraction + "00")[:2], 10, 64)
		if c.FreightCents < 1 || c.FreightCents > 100000000 {
			return nil, row, ports.ErrShippingInput
		}
		seen[c.Key] = true
		lines = append(lines, statementLine{row, c})
	}
	if len(lines) == 0 {
		return nil, 1, ports.ErrShippingInput
	}
	// Acquire package locks in a consistent order across concurrent imports.
	slices.SortStableFunc(lines, func(a, b statementLine) int { return strings.Compare(a.entry.Tracking, b.entry.Tracking) })
	return lines, 0, nil
}

// ImportFreightStatement accepts verified carrier billing data only. The first
// unknown AWB or conflicting line aborts the entire batch including audit rows.
func (r *MarketplaceRepository) ImportFreightStatement(ctx context.Context, actor int64, raw string) (matched int, rejected int, resultErr error) {
	defer func() { observability.Observe(observability.FreightImport, resultErr) }()
	lines, bad, err := parseStatement(raw)
	if err != nil {
		return 0, bad, err
	}
	err = WithinTransaction(ctx, r.pool, func(ctx context.Context, tx pgx.Tx) error {
		a, err := marketplaceIdentity(ctx, tx, actor)
		if err != nil {
			return err
		}
		if a.role != "super_admin" {
			return ports.ErrForbidden
		}
		for _, line := range lines {
			if err := recordFreight(ctx, tx, actor, line.entry); err != nil {
				if errors.Is(err, ports.ErrShippingInput) {
					bad = line.row
				}
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, bad, fmt.Errorf("freight import: %w", err)
	}
	return len(lines), 0, nil
}
