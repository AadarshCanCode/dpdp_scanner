# Security

dpdp-scan connects to databases that hold personal data, so security reports are
taken seriously.

## Reporting a vulnerability

Please **do not open a public issue**. Use GitHub's private reporting instead:
go to the **Security** tab of this repository and choose **Report a vulnerability**.

Include what you found, how to reproduce it, and the version (`dpdp-scan version`).
You should get a first reply within 7 days.

## What counts

Especially welcome:

- any way a sampled value could end up in output, a file, a log or an error message
- any way a password or connection string could be printed or written
- any write to the scanned database outside `demo-db`
- SQL injection through table or column names

## Design promises

- The scanner only runs `SELECT` statements and schema queries (except `demo-db`).
- Sampled values stay in memory and are discarded after classification.
- Reports and data maps contain table names, column names, categories and counts only.
- Passwords are masked in error messages.
- No network connections other than to the database you point it at.
