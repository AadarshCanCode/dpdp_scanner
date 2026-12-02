package scan

import (
	"context"
	"fmt"
	"strings"

	"github.com/vnigoated/dpdp_scanner/datamap"
	"github.com/vnigoated/dpdp_scanner/db"
)

// CheckMap checks that every table and column named in the data map exists in
// the live database. It only reads the schema.
func CheckMap(ctx context.Context, c *db.Conn, m *datamap.Map) error {
	tables, err := c.Tables(ctx)
	if err != nil {
		return err
	}
	schema := map[string]*db.Table{}
	for i := range tables {
		schema[tables[i].Name] = &tables[i]
	}
	var errs []string
	need := func(table, col, what string) {
		t, ok := schema[table]
		if !ok {
			errs = append(errs, fmt.Sprintf("table %s (%s) does not exist in the database", table, what))
			return
		}
		if col != "" {
			if _, ok := t.Column(col); !ok {
				errs = append(errs, fmt.Sprintf("column %s.%s (%s) does not exist in the database", table, col, what))
			}
		}
	}
	for _, name := range m.TableNames() {
		t := m.Tables[name]
		need(name, "", "mapped table")
		if t.Link != nil {
			need(name, t.Link.Column, "link column")
			if t.Link.Parent != "" {
				need(t.Link.Parent, t.Link.ParentColumn, "link parent column")
			}
		}
		for _, c := range t.ColumnNames() {
			need(name, c, "personal column")
		}
		if t.SoftDeleteColumn != "" {
			need(name, t.SoftDeleteColumn, "soft delete column")
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("data map does not match the database (re-run scan or fix the map):\n  %s", strings.Join(errs, "\n  "))
	}
	return nil
}
