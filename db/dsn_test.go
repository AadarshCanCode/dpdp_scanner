package db

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestCleanPostgres(t *testing.T) {
	cases := []struct {
		in, wantSchema string
		keep, drop     []string
		simple         bool
	}{
		{in: "postgresql://u:p@h:5432/db?schema=app&sslmode=require", wantSchema: "app", keep: []string{"sslmode"}, drop: []string{"schema"}},
		{in: "postgres://u:p@h:6543/db?pgbouncer=true&connection_limit=1", drop: []string{"pgbouncer", "connection_limit"}, simple: true},
		{in: "postgres://u:p@h:5432/db?pool_timeout=0&connect_timeout=5", keep: []string{"connect_timeout"}, drop: []string{"pool_timeout"}},
		{in: "postgres://u:p@h/db", wantSchema: ""},
	}
	for _, c := range cases {
		out, schema, err := cleanPostgres(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		u, _ := url.Parse(out)
		q := u.Query()
		if schema != c.wantSchema {
			t.Errorf("%s: schema %q, want %q", c.in, schema, c.wantSchema)
		}
		for _, k := range c.keep {
			if !q.Has(k) {
				t.Errorf("%s: lost %s", c.in, k)
			}
		}
		for _, k := range c.drop {
			if q.Has(k) {
				t.Errorf("%s: kept %s", c.in, k)
			}
		}
		if got := q.Get("default_query_exec_mode") == "simple_protocol"; got != c.simple {
			t.Errorf("%s: simple protocol %v, want %v", c.in, got, c.simple)
		}
		if p, _ := u.User.Password(); p != "p" {
			t.Errorf("%s: password changed", c.in)
		}
	}
}

func TestMySQLTLS(t *testing.T) {
	cases := map[string]string{
		"sslaccept=strict":               "true",
		"ssl-mode=REQUIRED":              "skip-verify",
		"sslmode=require":                "skip-verify",
		"ssl-mode=VERIFY_IDENTITY":       "true",
		"ssl=true":                       "true",
		"tls=custom":                     "custom",
		"connection_limit=5":             "",
		"ssl-mode=DISABLED":              "false",
		"sslaccept=accept_invalid_certs": "skip-verify",
	}
	for in, want := range cases {
		q, _ := url.ParseQuery(in)
		if got := mysqlTLS(q); got != want {
			t.Errorf("%s: tls %q, want %q", in, got, want)
		}
	}
}

func TestDSNFromEnvFile(t *testing.T) {
	cases := []struct{ name, body, want, from string }{
		{"prisma", "# app\nNODE_ENV=production\nDATABASE_URL=\"postgresql://u:p@h:5432/db?schema=public\"\nDIRECT_URL='postgresql://u:p@h:5432/direct'\n",
			"postgresql://u:p@h:5432/direct", "DIRECT_URL"},
		{"plain", "export DATABASE_URL=mysql://u:p@h:3306/shop # main db\r\nREDIS_URL=redis://x\r\n",
			"mysql://u:p@h:3306/shop", "DATABASE_URL"},
		{"other name", "REDIS_URL=redis://x\nAPP_DB_URL=postgres://u:p@h/db\n",
			"postgres://u:p@h/db", "APP_DB_URL"},
		{"laravel", "DB_CONNECTION=mysql\nDB_HOST=127.0.0.1\nDB_PORT=3306\nDB_DATABASE=shop\nDB_USERNAME=root\nDB_PASSWORD=s3cr@t\n",
			"mysql://root:s3cr%40t@127.0.0.1:3306/shop", "DB_HOST, DB_USERNAME, DB_PASSWORD, DB_DATABASE"},
		{"libpq", "PGHOST=db\nPGUSER=app\nPGPASSWORD=x\nPGDATABASE=shop\n",
			"postgres://app:x@db/shop", "PGHOST, PGUSER, PGPASSWORD, PGDATABASE"},
	}
	for _, c := range cases {
		p := filepath.Join(t.TempDir(), ".env")
		if err := os.WriteFile(p, []byte(c.body), 0o600); err != nil {
			t.Fatal(err)
		}
		got, from, err := DSNFromEnvFile(p)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want || from != c.from {
			t.Errorf("%s: got %q from %q, want %q from %q", c.name, got, from, c.want, c.from)
		}
	}
	p := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(p, []byte("REDIS_URL=redis://x\nSECRET=y\n"), 0o600)
	if _, _, err := DSNFromEnvFile(p); err == nil {
		t.Error("no database in file: want an error")
	}
}
