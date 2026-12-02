package db

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

// Tables reads every base table with its columns, primary key and foreign keys.
func (c *Conn) Tables(ctx context.Context) ([]Table, error) {
	switch c.Dialect {
	case SQLite:
		return c.sqliteTables(ctx)
	case Postgres, MySQL:
		return c.infoSchemaTables(ctx)
	}
	return nil, fmt.Errorf("unknown dialect %s", c.Dialect)
}

func (c *Conn) sqliteTables(ctx context.Context) ([]Table, error) {
	rows, err := c.DB.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, n)
	}
	rows.Close()

	var out []Table
	for _, n := range names {
		t := Table{Name: n}
		cr, err := c.DB.QueryContext(ctx, "PRAGMA table_info("+c.Q(n)+")")
		if err != nil {
			return nil, err
		}
		type pkcol struct {
			name string
			pos  int
		}
		var pks []pkcol
		for cr.Next() {
			var (
				cid, notnull, pk int
				name, typ        string
				dflt             sql.NullString
			)
			if err := cr.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
				cr.Close()
				return nil, err
			}
			t.Columns = append(t.Columns, Column{Name: name, Type: typ, Nullable: notnull == 0 && pk == 0})
			if pk > 0 {
				pks = append(pks, pkcol{name, pk})
			}
		}
		cr.Close()
		sort.Slice(pks, func(i, j int) bool { return pks[i].pos < pks[j].pos })
		for _, p := range pks {
			t.PrimaryKey = append(t.PrimaryKey, p.name)
		}

		fr, err := c.DB.QueryContext(ctx, "PRAGMA foreign_key_list("+c.Q(n)+")")
		if err != nil {
			return nil, err
		}
		for fr.Next() {
			var (
				id, seq                           int
				refTable, from                    string
				to, onUpdate, onDelete, matchKind sql.NullString
			)
			if err := fr.Scan(&id, &seq, &refTable, &from, &to, &onUpdate, &onDelete, &matchKind); err != nil {
				fr.Close()
				return nil, err
			}
			fk := ForeignKey{Column: from, RefTable: refTable, RefColumn: to.String}
			t.ForeignKeys = append(t.ForeignKeys, fk)
		}
		fr.Close()
		out = append(out, t)
	}
	// SQLite foreign keys may omit the referenced column; it then means the primary key.
	byName := map[string]*Table{}
	for i := range out {
		byName[out[i].Name] = &out[i]
	}
	for i := range out {
		for j, fk := range out[i].ForeignKeys {
			if fk.RefColumn == "" {
				if rt, ok := byName[fk.RefTable]; ok && len(rt.PrimaryKey) == 1 {
					out[i].ForeignKeys[j].RefColumn = rt.PrimaryKey[0]
				}
			}
		}
	}
	return out, nil
}

func (c *Conn) infoSchemaTables(ctx context.Context) ([]Table, error) {
	p := c.Dialect.Placeholder(1)
	byName := map[string]*Table{}
	var order []string

	rows, err := c.DB.QueryContext(ctx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = `+p+` AND table_type = 'BASE TABLE' ORDER BY table_name`, c.Schema)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		byName[n] = &Table{Name: n}
		order = append(order, n)
	}
	rows.Close()

	typeCol := "data_type"
	if c.Dialect == MySQL {
		typeCol = "column_type"
	}
	rows, err = c.DB.QueryContext(ctx, `SELECT table_name, column_name, `+typeCol+`, is_nullable
		FROM information_schema.columns WHERE table_schema = `+p+` ORDER BY table_name, ordinal_position`, c.Schema)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var tn, cn, typ, nullable string
		if err := rows.Scan(&tn, &cn, &typ, &nullable); err != nil {
			rows.Close()
			return nil, err
		}
		if t, ok := byName[tn]; ok {
			t.Columns = append(t.Columns, Column{Name: cn, Type: typ, Nullable: strings.EqualFold(nullable, "YES")})
		}
	}
	rows.Close()

	// Primary keys.
	//
	// On Postgres, information_schema.table_constraints only lists constraints on
	// tables the current user owns (or has privileges beyond SELECT on), so a
	// read-only user would see none. pg_catalog has no such filter.
	pkQuery := `SELECT kcu.table_name, kcu.column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema AND tc.table_name = kcu.table_name
		WHERE tc.constraint_type = 'PRIMARY KEY' AND tc.table_schema = ` + p + `
		ORDER BY kcu.table_name, kcu.ordinal_position`
	if c.Dialect == Postgres {
		pkQuery = `SELECT cl.relname, a.attname
			FROM pg_catalog.pg_constraint con
			JOIN pg_catalog.pg_class cl ON cl.oid = con.conrelid
			JOIN pg_catalog.pg_namespace n ON n.oid = cl.relnamespace
			CROSS JOIN LATERAL unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord)
			JOIN pg_catalog.pg_attribute a ON a.attrelid = cl.oid AND a.attnum = k.attnum
			WHERE con.contype = 'p' AND n.nspname = $1
			ORDER BY cl.relname, k.ord`
	}
	rows, err = c.DB.QueryContext(ctx, pkQuery, c.Schema)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var tn, cn string
		if err := rows.Scan(&tn, &cn); err != nil {
			rows.Close()
			return nil, err
		}
		if t, ok := byName[tn]; ok {
			t.PrimaryKey = append(t.PrimaryKey, cn)
		}
	}
	rows.Close()

	// Foreign keys (single-column ones are what the data map uses).
	var fkQuery string
	if c.Dialect == MySQL {
		fkQuery = `SELECT table_name, column_name, referenced_table_name, referenced_column_name
			FROM information_schema.key_column_usage
			WHERE table_schema = ? AND referenced_table_name IS NOT NULL`
	} else {
		// pg_catalog, not information_schema: see the note on primary keys.
		// Single-column foreign keys between tables of the scanned schema.
		fkQuery = `SELECT cl.relname, a.attname, rcl.relname, ra.attname
			FROM pg_catalog.pg_constraint con
			JOIN pg_catalog.pg_class cl ON cl.oid = con.conrelid
			JOIN pg_catalog.pg_namespace n ON n.oid = cl.relnamespace
			JOIN pg_catalog.pg_class rcl ON rcl.oid = con.confrelid
			JOIN pg_catalog.pg_namespace rn ON rn.oid = rcl.relnamespace
			JOIN pg_catalog.pg_attribute a ON a.attrelid = cl.oid AND a.attnum = con.conkey[1]
			JOIN pg_catalog.pg_attribute ra ON ra.attrelid = rcl.oid AND ra.attnum = con.confkey[1]
			WHERE con.contype = 'f' AND n.nspname = $1 AND rn.nspname = $1
			  AND array_length(con.conkey, 1) = 1
			ORDER BY cl.relname, a.attname`
	}
	rows, err = c.DB.QueryContext(ctx, fkQuery, c.Schema)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var tn, cn, rt, rc string
		if err := rows.Scan(&tn, &cn, &rt, &rc); err != nil {
			rows.Close()
			return nil, err
		}
		if t, ok := byName[tn]; ok {
			t.ForeignKeys = append(t.ForeignKeys, ForeignKey{Column: cn, RefTable: rt, RefColumn: rc})
		}
	}
	rows.Close()

	out := make([]Table, 0, len(order))
	for _, n := range order {
		out = append(out, *byName[n])
	}
	return out, nil
}

// SampleColumn returns up to n non-null values of one column as strings.
// The values are for detection only and must never be logged or stored.
func (c *Conn) SampleColumn(ctx context.Context, table, column string, n int) ([]string, error) {
	q := fmt.Sprintf("SELECT %s FROM %s WHERE %s IS NOT NULL LIMIT %d", c.Q(column), c.Q(table), c.Q(column), n)
	rows, err := c.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v any
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, ToString(v))
	}
	return out, rows.Err()
}

// RowCap is the most rows CountRows will count in one table.
const RowCap = 1_000_000

// CountRows counts a table's rows, stopping at RowCap+1 so huge tables stay
// cheap. A result above RowCap means "more than RowCap".
func (c *Conn) CountRows(ctx context.Context, table string) (int64, error) {
	q := fmt.Sprintf("SELECT COUNT(*) FROM (SELECT 1 AS x FROM %s LIMIT %d) t", c.Q(table), RowCap+1)
	var n int64
	err := c.DB.QueryRowContext(ctx, q).Scan(&n)
	return n, err
}

// ToString turns a scanned database value into text.
func ToString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(x)
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}
