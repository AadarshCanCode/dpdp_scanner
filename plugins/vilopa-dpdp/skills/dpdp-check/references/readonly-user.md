# A read-only database user for dpdp-scan

The user (or their DBA) runs these, not you. Replace the names and use a generated password.

## Postgres

```sql
CREATE ROLE dpdp_scan LOGIN PASSWORD 'YOUR_GENERATED_PASSWORD';
GRANT CONNECT ON DATABASE app TO dpdp_scan;
GRANT USAGE ON SCHEMA public TO dpdp_scan;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO dpdp_scan;
ALTER ROLE dpdp_scan SET default_transaction_read_only = on;
```

On managed services (RDS, Cloud SQL, Supabase, Neon) the same SQL works from an admin
connection. A read replica is even safer.

## MySQL

```sql
CREATE USER 'dpdp_scan'@'%' IDENTIFIED BY 'generated-password';
GRANT SELECT, SHOW VIEW ON app.* TO 'dpdp_scan'@'%';
```

## SQLite

Scan a copy of the file, not the live one.

## Afterwards

Drop the user when done (`DROP ROLE dpdp_scan;` / `DROP USER 'dpdp_scan'@'%';`) or keep it for
regular re-scans.
