# Changelog

## v0.1.1 (2026-12-03)

- Fix: on Postgres, scanning as a read-only user (as recommended) found no primary or
  foreign keys, so it could not find the user table or any links. Keys are now read from
  `pg_catalog`, which shows them for every table the user can read. Scans as the owner are
  unchanged. MySQL was not affected. New test: a read-only scan must match the owner's.

- Claude Code plugin `vilopa-dpdp` with the `dpdp-check` skill: runs dpdp-scan and explains
  the report, helps review `datamap.yaml`, and reviews schema and migration files when there is
  no database access. Never handles database passwords or shows personal data values.

## v0.1.0 (2026-12-02)

First public version.

- `scan`: finds personal data in Postgres, MySQL and SQLite; detects email, Indian
  mobile numbers, PAN, Aadhaar-like numbers (Verhoeff), UPI IDs, card numbers (Luhn),
  IP addresses, names, addresses, pincodes, dates of birth, gender, and personal data
  inside free text; finds the user table and how each table links to it; writes
  `datamap.yaml`
- `report`: DPDP engineering readiness report as one HTML page (and optional JSON)
- `map check`: validates a data map and checks it against the database
- `demo-db`: fake Indian D2C shop database for trying it out
