# autoshift

A self-contained Go command-line tool for **European automotive supply-chain
capacity and workforce adjustment planning**. It lets parts-supplier capacity
planners batch-evaluate a list of local factories and production lines and
decide, per line, whether to **convert** to EV, **retain**, or **shut down**,
then aggregates net headcount changes, phased transition schedules, and
scheme-to-scheme diffs.

The tool is read-only with respect to its source files: all results are written
to an output directory **atomically**, so repeated runs are idempotent and a
mid-run failure never leaves half-finished results behind.

## Requirements

- Go 1.26 (stdlib only, no external modules)
- Docker (optional, for container builds)

## Build

```sh
go build -o autoshift .
# or
make build
```

## Usage

```
autoshift <subcommand> [flags]
```

### `calc` — classify lines and aggregate country job deltas

```sh
./autoshift calc \
  --input lines.csv \
  --output out \
  --year 2030 \
  --ev-ratio 0.6 \
  --energy-cost 1.0
```

Each line is classified as `convert`, `retain` or `shutdown`; per-country net
job change and investment are written to `out/calc-result.json`.

### `plan` — phased transition schedule

```sh
./autoshift plan \
  --input lines.csv \
  --output out \
  --year 2027 \
  --ev-ratio 0.6 \
  --energy-cost 1.2
```

Lines that must transition are ordered by effective cost per head (most
expensive first) and spread across yearly batches from 2026 to the target year.
Cumulative job and investment roll-ups are written to `out/plan-result.json`.

### `diff` — compare two schemes

```sh
./autoshift diff \
  --input-a out-a/calc-result.json \
  --input-b out-b/calc-result.json \
  --output out-diff
```

Reports per-country and total job/investment deltas in
`out-diff/diff-result.json`.

### Common flags

| Flag           | calc | plan | diff | Description                                  |
|----------------|:----:|:----:|:----:|----------------------------------------------|
| `--input`      |  ✓   |  ✓   |      | CSV/TSV file, or `-` for stdin               |
| `--output`     |  ✓   |  ✓   |  ✓   | Output directory                             |
| `--year`       |  ✓   |  ✓   |      | Target year, `<= 2035`                       |
| `--ev-ratio`   |  ✓   |  ✓   |      | Projected EV penetration in `[0,1]`          |
| `--energy-cost`|  ✓   |  ✓   |      | Energy cost scaling multiplier (default 1.0) |
| `--country`    |  ✓   |  ✓   |      | Restrict to one country                      |
| `--format`     |  ✓   |  ✓   |      | `csv` / `tsv` / `auto` delimiter override    |
| `--input-a/b`  |      |      |  ✓   | Calc result JSON files to compare            |

## Input format

UTF-8 **CSV** (comma) or **TSV** (tab) — detected from the `.csv` / `.tsv` /
`.tab` extension, overridable with `--format`. One production line per row with
a header row. Required columns (aliases accepted, case-insensitive):

| Canonical     | Aliases                                  |
|---------------|------------------------------------------|
| `country`     | `所在国`, `nation`                        |
| `drive_type`  | `驱动类型`, `drive` (`ice`/`hev`/`ev`/`纯电`/`混合`) |
| `personnel`   | `人员数`, `headcount`                      |
| `energy_cost` | `能耗`, `energy`                          |
| `tax_cost`    | `税费`, `tax`                             |

Example `lines.csv`:

```csv
country,drive_type,personnel,energy_cost,tax_cost
Germany,ICE,100,1000,500
France,ICE,10,1000,500
Italy,EV,50,800,300
```

`--input -` reads from standard input (useful for piping).

## Decision rules (`calc`)

- **EV** lines are always **retained**.
- **ICE** lines, when `--ev-ratio >= 0.5`, must transition: **convert** if the
  effective cost per head `(energy*energy-cost + tax) / personnel <= 50`, else
  **shut down**. Below `0.5` they are **retained**.
- **HEV** lines **convert** when `--ev-ratio >= 0.7`, else **retained**.

Job impact: convert loses 15% (ICE) / 10% (HEV) of headcount; shutdown loses
all. Investment: convert = `25/head + 50% of effective energy cost`; shutdown =
`10/head` severance.

## Output

All results are JSON, written to `--output`:

- `calc-result.json` — per-line decisions and per-country summaries.
- `plan-result.json` — yearly phases with cumulative roll-ups.
- `diff-result.json` — per-country and total deltas.

## Exit codes

| Code | Meaning                                                 |
|-----:|---------------------------------------------------------|
| `0`  | success                                                 |
| `1`  | usage or I/O error                                      |
| `2`  | validation error (bad params, missing columns, out-of-range values, year `> 2035`); the offending **line number** and **reason** are written to stderr |

## Testing

```sh
go test -timeout=120s -count=1 ./...
# or
make test
```

Tests cover normal paths, error paths, state transitions (retain→convert→shutdown
and phase ordering), context cancellation, failure recovery (atomic write
cleanup) and concurrent writes — with no external services.

## Docker

Build a local image (host architecture):

```sh
docker build -t autoshift:dev .
```

Run against mounted data (the container's working directory is `/work`):

```sh
docker run --rm -v "$PWD:/work" autoshift:dev \
  calc --input lines.csv --output out --year 2030 --ev-ratio 0.6 --energy-cost 1.0
```

Multi-architecture builds (amd64 + arm64) via buildx:

```sh
docker buildx build --platform linux/amd64,linux/arm64 -t autoshift:multi --push .
# or per-arch, loadable locally:
docker buildx build --platform linux/amd64 --load -t autoshift:amd64 .
docker buildx build --platform linux/arm64 --load -t autoshift:arm64 .
```

The final image is `scratch`-based and contains only the static binary.

## Project layout

```
main.go                     CLI dispatch, flag parsing, exit codes
internal/model/             domain types, params, structured errors
internal/input/             CSV/TSV reader, header/delimiter handling, validation
internal/calc/              decision engine + country aggregation
internal/plan/              phased transition scheduler
internal/diff/              scheme comparator + result loader
internal/output/            atomic, idempotent JSON writer
```
