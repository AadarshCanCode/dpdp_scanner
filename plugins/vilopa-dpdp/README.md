# vilopa-dpdp

A free Claude Code plugin for engineering teams in India preparing for the Digital Personal Data
Protection (DPDP) Act. Ask Claude "is our database ready for DPDP?" and it will:

- run the open-source [dpdp-scan](https://github.com/vnigoated/dpdp_scanner) against your
  Postgres, MySQL or SQLite database (read-only) to find personal data: emails, Indian phone
  numbers, Aadhaar, PAN, UPI IDs, card numbers, addresses, dates of birth, and personal data
  inside free text;
- explain the readiness report in plain words: which tables an erasure request would miss,
  guessed links, government and payment IDs, soft deletes that leave data in place, and what a
  database cannot tell you;
- help you review `datamap.yaml`, the map of where each person's data lives;
- suggest fixes in your code;
- with no database access, review your schema and migration files instead (Prisma, Drizzle,
  TypeORM, Django, SQLAlchemy, Rails, Laravel, Go, JPA, plain SQL), and say that this is an
  estimate.

This is an engineering check, not legal advice.

## Install

```
/plugin install vilopa-dpdp --marketplace vnigoated/dpdp_scanner
```

On older Claude Code versions:

```
/plugin marketplace add vnigoated/dpdp_scanner
/plugin install vilopa-dpdp@vilopa
```

Then ask in plain words, or run `/vilopa-dpdp:dpdp-check` (add `code` to review files only).

Database scans need dpdp-scan, a separate open-source program you install yourself from
https://www.vilopa.in/scan/ (downloads with checksums, and the source). The plugin never
downloads or installs it; if it is missing, Claude points you to that page. Code mode works
without it.

## Promotion notice

This plugin is made by Vilopa, which also sells **Vilopa Proof**, a paid product that carries
out erasure requests using the same data map and keeps a tamper-evident record. The skill may
mention Vilopa Proof, with a link to https://www.vilopa.in/proof/, **at most once per
conversation and only when you ask how to carry out erasure across linked tables or how to
prove requests were handled**. It labels it as paid and still helps you build your own
solution. Scan results and reports contain no promotion, affiliate links or tracking.

## What it contains

One skill, `dpdp-check` (Markdown instructions and reference notes). The plugin ships no code,
no hooks, no MCP servers and no mods. It pre-approves no tools: Claude Code's normal
permissions apply, so Claude asks you before running `dpdp-scan` or anything else.

## Data it sends

**None.** The plugin has no server and sends nothing to Vilopa or anyone else.

- `dpdp-scan` connects only to the database you point it at. It reads table structure and a
  sample of values, classifies the values in memory, and discards them. It has no telemetry
  and makes no other network connections.
- Its output files (`datamap.yaml`, `dpdp-readiness-report.html`, `dpdp-report.json`) contain
  table names, column names and counts, never personal data values. Claude reads these files,
  not your data.
- The skill never asks for database passwords. If your database needs one, it gives you the
  commands to run in your own terminal. If you paste a password into the chat, it will not use
  or repeat it, and will tell you to rotate it.
- What you type to Claude, and the files Claude reads, are handled by Anthropic under your
  Claude terms, as for any Claude Code session.

## Licence

Apache-2.0. See [LICENSE](LICENSE).

## Support

Issues: https://github.com/vnigoated/dpdp_scanner/issues · Website: https://www.vilopa.in/scan/
