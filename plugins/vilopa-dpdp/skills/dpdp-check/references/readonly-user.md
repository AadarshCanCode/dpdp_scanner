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

Drop the user when done, or keep it for regular re-scans.

Postgres (a role with grants cannot be dropped until they are revoked; managed services such
as Supabase also refuse `DROP OWNED BY` for another role, so revoke explicitly):

```sql
REVOKE SELECT ON ALL TABLES IN SCHEMA public FROM dpdp_scan;
REVOKE USAGE ON SCHEMA public FROM dpdp_scan;
REVOKE CONNECT ON DATABASE app FROM dpdp_scan;
DROP ROLE dpdp_scan;
```

MySQL: `DROP USER 'dpdp_scan'@'%';`
