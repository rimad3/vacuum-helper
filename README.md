# vacuum-helper

`vac` runs SQLite incremental vacuum through the `sqlite3` shell and reports page counts before and after. It does not link SQLite, so the build needs no cgo or third-party Go packages.

## Quick start

Install the CLI:

```sh
go install github.com/rimad3/vacuum-helper@latest
```

Run it against a database in incremental auto-vacuum mode:

```sh
vac app.db --pages 200
```

Sample output:

```text
database: app.db
page_count: 18432 -> 18256
freelist_count: 217 -> 41
reclaimed_pages: 176
```

The database must have `PRAGMA auto_vacuum=INCREMENTAL`. Check and set it once if needed:

```sh
sqlite3 app.db "PRAGMA auto_vacuum;"
sqlite3 app.db "PRAGMA auto_vacuum=INCREMENTAL; VACUUM;"
```

## How it works

1. Read `page_count`, `freelist_count`, and `auto_vacuum` with `sqlite3 -batch -noheader`.
2. Stop if `auto_vacuum` is not `2` (incremental).
3. Run `PRAGMA incremental_vacuum(N);` with the requested page limit.
4. Read the same counters again and report the difference.

The `reclaimed_pages` value is the drop in `freelist_count`. `page_count` usually drops by the same amount unless other connections are writing during the run.

## Options

| Flag | Default | Description |
| --- | --- | --- |
| `--pages` | `200` | Maximum pages to remove from the freelist per run. |
| `--sqlite3` | `sqlite3` | Path to the SQLite shell binary. |
| `--json` | `false` | Print the report as JSON instead of text. |

JSON output uses stable field names:

```json
{
  "before": {"page_count": 18432, "freelist_count": 217, "auto_vacuum": 2},
  "after": {"page_count": 18256, "freelist_count": 41, "auto_vacuum": 2},
  "requested_pages": 200,
  "reclaimed_pages": 176
}
```

## Development

```sh
go test ./...
go vet ./...
```

The tests use a table-driven fake runner, so they do not need a local SQLite installation.

## Limitations

- Requires the `sqlite3` command-line shell on `PATH`.
- Does not change `auto_vacuum` mode; that is a one-time database setting.
- Reports counters only. It does not measure file size, WAL state, or concurrent writes.
