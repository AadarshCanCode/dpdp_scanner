# Reviewing datamap.yaml

`dpdp-scan scan` writes this file. It contains table and column names, never values. Review it
with the user, top to bottom.

```yaml
version: 1
dialect: postgres
confirmed: false          # set true only after the user has reviewed it
subject:                  # the table and key that identify one person
  table: users
  key: id
tables:
  orders:
    link:                 # how a row belongs to a person
      column: user_id     # orders.user_id = users.id
    erase: anonymize      # delete | anonymize | soft | skip
    columns:
      payment_upi: {category: upi_id, source: values+name, match: 1, type: text, nullable: true}
  order_items:
    link:                 # multi-hop: order_items.order_id -> orders.id -> orders.user_id
      column: order_id
      parent: orders
      parent_column: id
    erase: delete
  support_tickets:
    link:
      column: customer_id
      guessed: true       # from the column name, not a foreign key: confirm, then remove
    erase: anonymize
    columns:
      message: {category: free_text, contains: [phone], ...}
  marketing_leads:        # no link: requests will not reach this table
    erase: skip
```

## What to check

1. **subject**: is this really the table that identifies one person? Some apps use `accounts`,
   `customers` or `profiles`. Re-scan with `--subject-table` and `--subject-key` if it is wrong.
2. **link** on every table:
   - No `link`: the table is invisible to requests. Add a foreign key in the schema, or add a
     link by hand to a column that holds the user key, or decide the data should not be kept.
   - `guessed: true`: the scanner matched a name like `customer_id`. Confirm in the code that it
     holds `users.id`, then delete the `guessed` line. Better: add a real foreign key.
   - `parent`: a chain. Check every hop.
3. **erase** per table:
   - `delete`: remove the person's rows. Most tables.
   - `anonymize`: keep the row, overwrite personal columns (and unlink where allowed). Use for
     records you must keep, such as invoices for tax law.
   - `soft`: set the table's `soft_delete_column` and anonymize. Only setting a flag is not
     erasure; the personal columns must still be overwritten.
   - `skip`: leave alone (export still includes it). Needs a written reason.
   If a NOT NULL or unique constraint would break, set `anonymize_to` on the column: `"NULL"`, or
   text where `{tag}` becomes a per-request tag, e.g. `anonymize_to: "erased-{tag}@example.invalid"`.
4. **columns**: remove ones that are not personal data (e.g. a `status` column the scanner
   flagged by name); add ones it missed. `source` says how it was found (`name`, `values`,
   `values+name`, `free_text`); `match` is the share of sampled values that matched.
5. Run `dpdp-scan map check`. To also confirm every table and column exists in the database,
   the user runs it in their own terminal with their connection set, as in the main skill.
   It prints the erase order (children before parents) and the map's sha256.
6. Only then, and only if the user agrees, set `confirmed: true`.

Commit the reviewed map next to the schema and re-scan when the schema changes.
