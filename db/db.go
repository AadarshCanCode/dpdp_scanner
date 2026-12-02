// Package db connects to the customer's database and hides the differences
// between Postgres, MySQL and SQLite (quoting, placeholders, schema queries).
package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// Dialect is one of "postgres", "mysql", "sqlite".
type Dialect string

const (
	Postgres Dialect = "postgres"
	MySQL    Dialect = "mysql"
	SQLite   Dialect = "sqlite"
)

// Quote quotes an identifier (table or column name).
func (d Dialect) Quote(id string) string {
	if d == MySQL {
		return "`" + strings.ReplaceAll(id, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(id, `"`, `""`) + `"`
}

// Placeholder returns the n-th (1-based) bind parameter marker.
func (d Dialect) Placeholder(n int) string {
	if d == Postgres {
		return "$" + strconv.Itoa(n)
	}
	return "?"
}

// Now is the SQL expression for the current timestamp.
func (d Dialect) Now() string { return "CURRENT_TIMESTAMP" }

// Conn is an open database connection plus its dialect and schema.
type Conn struct {
	DB      *sql.DB
	Dialect Dialect
	Schema  string // Postgres schema or MySQL database name; empty for SQLite
}

// Open connects using a URL-style DSN:
//
//	postgres://user:pass@host:5432/db?sslmode=disable
//	mysql://user:pass@host:3306/db
//	sqlite://path/to/file.db   (or a path ending in .db / .sqlite)
//
// schema is the Postgres schema to scan (default "public"); ignored otherwise.
func Open(dsn, schema string) (*Conn, error) {
	var (
		driver, src string
		c           = &Conn{}
	)
	switch {
	case strings.HasPrefix(dsn, "postgres://"), strings.HasPrefix(dsn, "postgresql://"):
		clean, urlSchema, err := cleanPostgres(dsn)
		if err != nil {
			return nil, err
		}
		driver, src, c.Dialect = "pgx", clean, Postgres
		c.Schema = schema
		if c.Schema == "" {
			c.Schema = urlSchema
		}
		if c.Schema == "" {
			c.Schema = "public"
		}
	case strings.HasPrefix(dsn, "mysql://"), strings.HasPrefix(dsn, "mysql2://"), strings.HasPrefix(dsn, "mariadb://"):
		u, err := url.Parse(dsn)
		if err != nil {
			return nil, fmt.Errorf("bad mysql DSN: %w", err)
		}
		pass, _ := u.User.Password()
		host := u.Host
		if u.Port() == "" {
			host += ":3306"
		}
		dbname := strings.TrimPrefix(u.Path, "/")
		if dbname == "" {
			return nil, fmt.Errorf("mysql DSN needs a database name, e.g. mysql://user:pass@host:3306/shop")
		}
		in, q := u.Query(), url.Values{}
		for k, v := range in {
			if mysqlParams[k] {
				q[k] = v
			}
		}
		if tls := mysqlTLS(in); tls != "" {
			q.Set("tls", tls)
		}
		q.Set("parseTime", "true")
		src = fmt.Sprintf("%s:%s@tcp(%s)/%s?%s", u.User.Username(), pass, host, dbname, q.Encode())
		driver, c.Dialect, c.Schema = "mysql", MySQL, dbname
	case strings.HasPrefix(dsn, "sqlite://"), strings.HasSuffix(dsn, ".db"), strings.HasSuffix(dsn, ".sqlite"):
		path := strings.TrimPrefix(dsn, "sqlite://")
		driver, src, c.Dialect = "sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", SQLite
	default:
		return nil, fmt.Errorf("unsupported DSN %q: use postgres://, mysql:// or sqlite://", redact(dsn))
	}
	d, err := sql.Open(driver, src)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := d.PingContext(ctx); err != nil {
		d.Close()
		return nil, fmt.Errorf("cannot connect to %s: %w", redact(dsn), err)
	}
	c.DB = d
	return c, nil
}

// redact hides the password in a DSN so it never reaches logs or errors.
func redact(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil {
		return dsn
	}
	if _, ok := u.User.Password(); ok {
		u.User = url.UserPassword(u.User.Username(), "xxxxx")
	}
	return u.String()
}

// Close closes the connection.
func (c *Conn) Close() error { return c.DB.Close() }

// Q quotes an identifier in this connection's dialect.
func (c *Conn) Q(id string) string { return c.Dialect.Quote(id) }

// Column describes one table column.
type Column struct {
	Name     string
	Type     string
	Nullable bool
}

// ForeignKey is a single-column foreign key.
type ForeignKey struct {
	Column    string
	RefTable  string
	RefColumn string
}

// Table describes one table.
type Table struct {
	Name        string
	Columns     []Column
	PrimaryKey  []string
	ForeignKeys []ForeignKey
	RowEstimate int64
}

// Column returns the named column, if present.
func (t *Table) Column(name string) (Column, bool) {
	for _, c := range t.Columns {
		if c.Name == name {
			return c, true
		}
	}
	return Column{}, false
}

// IsTextType reports whether a column type holds text worth sampling.
func IsTextType(typ string) bool {
	t := strings.ToLower(typ)
	for _, k := range []string{"char", "text", "string", "clob", "json", "inet", "cidr"} {
		if strings.Contains(t, k) {
			return true
		}
	}
	return t == "" // SQLite columns may have no declared type
}

// IsBigNumberType reports whether a column may hold phone or Aadhaar numbers stored as numbers.
func IsBigNumberType(typ string) bool {
	t := strings.ToLower(typ)
	return strings.Contains(t, "bigint") || strings.Contains(t, "numeric") || strings.Contains(t, "decimal") || t == "int8"
}
