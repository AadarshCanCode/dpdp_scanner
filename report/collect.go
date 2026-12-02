package report

import (
	"context"
	"fmt"

	"github.com/vnigoated/dpdp_scanner/datamap"
	"github.com/vnigoated/dpdp_scanner/db"
)

// Collect reads the schema and row counts for the mapped tables, then builds
// the report. It only reads.
func Collect(ctx context.Context, c *db.Conn, m *datamap.Map) (*Report, error) {
	tables, err := c.Tables(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading schema: %w", err)
	}
	rows := map[string]int64{}
	for name := range m.Tables {
		n, err := c.CountRows(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("counting rows in %s: %w", name, err)
		}
		rows[name] = n
	}
	return Build(m, tables, rows), nil
}
