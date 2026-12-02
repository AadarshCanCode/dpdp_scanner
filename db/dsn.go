package db

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
)

// Connection URLs copied from an app's .env often carry settings meant for the
// app's own library (Prisma's ?schema=public&connection_limit=5, ?pgbouncer=true,
// ?sslaccept=strict), which the database drivers here reject. These helpers keep
// what the drivers understand, translate the SSL settings, and drop the rest.

// Postgres URL parameters passed through to the driver.
var pgParams = map[string]bool{
	"sslmode": true, "sslrootcert": true, "sslcert": true, "sslkey": true,
	"sslpassword": true, "sslsni": true, "connect_timeout": true,
	"application_name": true, "target_session_attrs": true, "options": true,
	"search_path": true,
}

// MySQL URL parameters passed through to the driver.
var mysqlParams = map[string]bool{
	"tls": true, "charset": true, "collation": true, "loc": true, "timeout": true,
	"readTimeout": true, "writeTimeout": true, "allowCleartextPasswords": true,
	"allowNativePasswords": true, "serverPubKey": true,
}

// cleanPostgres returns a Postgres URL the driver accepts, and the schema named
// by a Prisma-style ?schema= parameter (if any).
func cleanPostgres(dsn string) (string, string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", "", fmt.Errorf("bad postgres URL: %w", err)
	}
	in, out := u.Query(), url.Values{}
	schema := in.Get("schema")
	for k, v := range in {
		if pgParams[k] {
			out[k] = v
		}
	}
	// PgBouncer (and Supabase's transaction pooler) in transaction mode cannot
	// keep prepared statements between queries.
	if strings.EqualFold(in.Get("pgbouncer"), "true") || u.Port() == "6543" {
		out.Set("default_query_exec_mode", "simple_protocol")
	}
	u.RawQuery = out.Encode()
	return u.String(), schema, nil
}

// mysqlTLS translates common SSL settings to the driver's tls parameter.
func mysqlTLS(q url.Values) string {
	if v := q.Get("tls"); v != "" {
		return v
	}
	switch strings.ToLower(q.Get("sslaccept")) {
	case "strict":
		return "true"
	case "accept_invalid_certs":
		return "skip-verify"
	}
	mode := q.Get("ssl-mode")
	if mode == "" {
		mode = q.Get("sslmode")
	}
	switch strings.ToLower(mode) {
	case "verify_ca", "verify_identity", "verify-ca", "verify-full":
		return "true"
	case "required", "require":
		return "skip-verify"
	case "preferred", "prefer":
		return "preferred"
	case "disabled", "disable":
		return "false"
	}
	if strings.EqualFold(q.Get("ssl"), "true") {
		return "true"
	}
	return ""
}

// DSNFromEnvFile finds a database connection in a .env file. It returns the
// connection URL and the name of the variable(s) it came from, never printing
// the value. It looks for a URL variable first, then for separate
// host/user/password/database variables (Laravel DB_*, libpq PG*, MYSQL_*).
func DSNFromEnvFile(path string) (dsn, from string, err error) {
	env, err := readEnvFile(path)
	if err != nil {
		return "", "", err
	}
	urlVars := []string{
		"DPDP_DSN", "DIRECT_URL", "DATABASE_URL", "DB_URL", "DATABASE_DSN",
		"POSTGRES_URL_NON_POOLING", "POSTGRES_URL", "POSTGRESQL_URL", "PG_URL",
		"SUPABASE_DB_URL", "MYSQL_URL", "MYSQL_DATABASE_URL", "MARIADB_URL",
	}
	for _, k := range urlVars {
		if v := env[k]; v != "" && supportedURL(v) {
			return v, k, nil
		}
	}
	// Any other *_URL / *_DSN variable holding a database URL.
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v := env[k]; (strings.HasSuffix(k, "_URL") || strings.HasSuffix(k, "_DSN")) && supportedURL(v) {
			return v, k, nil
		}
	}
	// Separate variables.
	for _, s := range []struct{ scheme, host, port, user, pass, db, conn string }{
		{"", "DB_HOST", "DB_PORT", "DB_USERNAME", "DB_PASSWORD", "DB_DATABASE", "DB_CONNECTION"},
		{"", "DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME", "DB_ENGINE"},
		{"postgres", "PGHOST", "PGPORT", "PGUSER", "PGPASSWORD", "PGDATABASE", ""},
		{"postgres", "POSTGRES_HOST", "POSTGRES_PORT", "POSTGRES_USER", "POSTGRES_PASSWORD", "POSTGRES_DB", ""},
		{"mysql", "MYSQL_HOST", "MYSQL_PORT", "MYSQL_USER", "MYSQL_PASSWORD", "MYSQL_DATABASE", ""},
	} {
		if env[s.host] == "" || env[s.db] == "" || env[s.user] == "" {
			continue
		}
		scheme := s.scheme
		if scheme == "" {
			c := strings.ToLower(env[s.conn])
			switch {
			case strings.Contains(c, "mysql"), strings.Contains(c, "maria"):
				scheme = "mysql"
			case strings.Contains(c, "pg"), strings.Contains(c, "postgres"):
				scheme = "postgres"
			case env[s.port] == "3306":
				scheme = "mysql"
			case env[s.port] == "5432":
				scheme = "postgres"
			default:
				continue
			}
		}
		host := env[s.host]
		if p := env[s.port]; p != "" {
			host += ":" + p
		}
		u := url.URL{Scheme: scheme, Host: host, Path: "/" + env[s.db],
			User: url.UserPassword(env[s.user], env[s.pass])}
		return u.String(), strings.Join([]string{s.host, s.user, s.pass, s.db}, ", "), nil
	}
	return "", "", fmt.Errorf("%s: no database connection found (looked for DATABASE_URL and similar, or DB_HOST/DB_USER/DB_PASSWORD/DB_NAME)", path)
}

func supportedURL(v string) bool {
	for _, p := range []string{"postgres://", "postgresql://", "mysql://", "mysql2://", "mariadb://"} {
		if strings.HasPrefix(v, p) {
			return true
		}
	}
	return false
}

// readEnvFile parses KEY=VALUE lines, ignoring comments and blank lines, and
// stripping an optional "export " prefix and matching quotes.
func readEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	env := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		} else if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i]) // inline comment on an unquoted value
		}
		env[k] = v
	}
	return env, sc.Err()
}
