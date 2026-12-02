# Contributing

Thanks for helping. Issues and pull requests are welcome.

## Good first contributions

- A detector the scanner misses (another Indian identifier, a column-name pattern)
- A false positive you hit, with a description of the column (never real values)
- Support for a database schema layout the link-finder gets wrong

**Never paste real personal data** into issues, tests or pull requests. Use made-up
values; `detect.VerhoeffDigit` and `detect.LuhnDigit` help make valid-looking test numbers.

## Development

```sh
go test ./...          # SQLite, no setup needed
gofmt -l .             # must print nothing
go vet ./...
```

To test against real Postgres and MySQL (needs Docker):

```sh
docker compose up -d
DPDP_TEST_DSN="postgres://dpdp:dpdp@127.0.0.1:54329/shop?sslmode=disable" go test ./scan/
DPDP_TEST_DSN="mysql://dpdp:dpdp@127.0.0.1:33069/shop" go test ./scan/
```

CI runs all of these on every pull request.

## Licence

By contributing, you agree your contribution is licensed under the Apache License 2.0.
