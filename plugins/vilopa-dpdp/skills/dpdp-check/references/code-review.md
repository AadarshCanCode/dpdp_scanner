# Code mode: DPDP review without a database

Use when there is no database access. Say first: "This is an estimate from the code. A
dpdp-scan run against a staging database is more accurate, because it also checks real values."
Do not open data dumps, fixtures or seed files with real-looking personal data to quote them.

## 1. Find the schema

Search for whichever exist:

| Stack | Where |
|---|---|
| Plain SQL | `migrations/`, `db/`, `schema.sql`, `*.sql` |
| Prisma | `prisma/schema.prisma` |
| Drizzle | `drizzle/`, files with `pgTable(` / `mysqlTable(` / `sqliteTable(` |
| TypeORM / MikroORM | `@Entity(` classes |
| Sequelize / Knex | `models/`, `migrations/`, `createTable(` |
| Django | `models.py`, `*/migrations/*.py` |
| SQLAlchemy / Alembic | `models.py`, `alembic/versions/` |
| Rails | `db/schema.rb`, `db/migrate/` |
| Laravel | `database/migrations/` |
| Go | `ent/schema/`, `gorm` structs, `sqlc` queries, `migrations/` |
| Spring / JPA | `@Entity` classes, Flyway `db/migration/`, Liquibase |

Use the latest state of the schema (final migrations, or the schema file).

## 2. Build the same map dpdp-scan would

- **Subject**: the table that identifies a person (usually `users`, `accounts`, `customers`).
- **Personal-data columns**, by name: email; phone, mobile; name, full_name, first/last;
  address, line1, city, pincode, zip; dob, birth; gender; aadhaar, uid; pan; upi, vpa; card,
  pan_number (card), last4; ip, ip_address, user_agent; device_id; lat/lng, location.
  Free-text columns that people type into: message, body, notes, comment, description, bio.
- **Links**: real foreign keys to the subject (or a chain through a parent). Columns like
  `customer_id` without a foreign key are guessed links. Tables with personal-data columns and
  no path to the subject are **not linked**.

Present it as a table: table, link (or "not linked"), personal columns, how you know.

## 3. Look for these in the code

- **Erasure**: is there a delete-account path? Does it only set `deleted_at` / `is_deleted`
  (soft delete) and leave the personal columns? Does it cover every linked table, or only
  `users`? Are cascades defined?
- **Government and payment IDs**: Aadhaar, PAN, full card numbers stored. Are they needed? Are
  they encrypted or masked?
- **Logs**: logging calls that include email, phone, request bodies or whole user objects.
- **Copies elsewhere**: analytics and CRM SDKs (Segment, Mixpanel, Amplitude, PostHog, HubSpot,
  Intercom, Sentry with user context), email providers, search indexes, caches, object storage
  uploads, data warehouse exports. Each needs its own erasure step.
- **Retention**: any scheduled job that deletes old data; inactive-account handling.
- **Backups**: configured expiry, if visible in infrastructure code.
- **Requests**: any endpoint or admin tool to export, correct or erase one user's data.

## 4. Report

Same shape as database mode: one-line summary, gaps, things to check, what the code cannot tell,
next three actions. Mark every count as estimated. End by suggesting a dpdp-scan run on staging
to confirm.
