// Command autoshift is a self-contained CLI for European automotive supply
// chain capacity and workforce adjustment planning. It reads UTF-8 CSV/TSV
// production-line files and offers three subcommands:
//
//	calc  - classify each line as convert/retain/shutdown and aggregate
//	        per-country net job changes.
//	plan  - build a year-by-year phased transition schedule weighted by
//	        energy and tax costs.
//	diff  - compare two calc results and report job/investment deltas.
//
// Results are written as JSON to an output directory atomically, so repeated
// runs are idempotent and a mid-run failure never leaves partial output.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/eurosupply/autoshift/internal/calc"
	"github.com/eurosupply/autoshift/internal/diff"
	"github.com/eurosupply/autoshift/internal/input"
	"github.com/eurosupply/autoshift/internal/model"
	"github.com/eurosupply/autoshift/internal/output"
	"github.com/eurosupply/autoshift/internal/plan"
)

const usage = `autoshift - European auto supply chain capacity & workforce adjustment tool

Usage:
  autoshift <subcommand> [flags]

Subcommands:
  calc   Classify lines (convert/retain/shutdown) and aggregate country job deltas.
  plan   Produce a phased transition schedule weighted by energy & tax costs.
  diff   Compare two calc results and report job/investment deltas.

Common flags (calc, plan):
  --input PATH      CSV/TSV file, or "-" for stdin (default "input.csv")
  --output DIR      Output directory for results (default "out")
  --year INT        Target transition year, <= 2035 (required)
  --ev-ratio FLOAT  Projected EV penetration in [0,1] (required)
  --energy-cost F   Energy cost scaling multiplier (default 1.0)
  --country NAME    Restrict to one country (optional)
  --format FMT      csv|tsv|auto delimiter override (default "auto")

diff flags:
  --input-a PATH    First calc result JSON (required)
  --input-b PATH    Second calc result JSON (required)
  --output DIR      Output directory for the diff result (default "out")

Exit codes:
  0 success  1 usage/IO error  2 validation error (bad params or data)
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "calc":
		return runCalc(ctx, args[1:], stdout, stderr)
	case "plan":
		return runPlan(ctx, args[1:], stdout, stderr)
	case "diff":
		return runDiff(ctx, args[1:], stdout, stderr)
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q\n\n%s", args[0], usage)
		return 1
	}
}

type sharedFlags struct {
	input      string
	output     string
	year       int
	evRatio    float64
	energyCost float64
	country    string
	format     string
}

func registerShared(fs *flag.FlagSet, sf *sharedFlags) {
	fs.StringVar(&sf.input, "input", "input.csv", "CSV/TSV file or '-' for stdin")
	fs.StringVar(&sf.output, "output", "out", "output directory")
	fs.IntVar(&sf.year, "year", 0, "target transition year (<= 2035)")
	fs.Float64Var(&sf.evRatio, "ev-ratio", -1, "projected EV penetration in [0,1]")
	fs.Float64Var(&sf.energyCost, "energy-cost", 1.0, "energy cost scaling multiplier")
	fs.StringVar(&sf.country, "country", "", "restrict to one country")
	fs.StringVar(&sf.format, "format", "auto", "csv|tsv|auto delimiter override")
}

func (sf sharedFlags) params() model.Params {
	return model.Params{
		Year:       sf.year,
		EVRatio:    sf.evRatio,
		EnergyCost: sf.energyCost,
		Country:    sf.country,
	}
}

func runCalc(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var sf sharedFlags
	fs := flag.NewFlagSet("calc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	registerShared(fs, &sf)
	if err := fs.Parse(args); err != nil {
		return 1
	}

	lines, err := readInput(ctx, sf.input, sf.format)
	if err != nil {
		return fail(stderr, err)
	}

	res, err := calc.Calculate(ctx, lines, sf.params())
	if err != nil {
		return fail(stderr, err)
	}

	if err := output.WriteJSON(sf.output, "calc-result.json", res); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "wrote %s\n", filepath.Join(sf.output, "calc-result.json"))
	return 0
}

func runPlan(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var sf sharedFlags
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	registerShared(fs, &sf)
	if err := fs.Parse(args); err != nil {
		return 1
	}

	lines, err := readInput(ctx, sf.input, sf.format)
	if err != nil {
		return fail(stderr, err)
	}

	res, err := plan.Plan(ctx, lines, sf.params())
	if err != nil {
		return fail(stderr, err)
	}

	if err := output.WriteJSON(sf.output, "plan-result.json", res); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "wrote %s\n", filepath.Join(sf.output, "plan-result.json"))
	return 0
}

func runDiff(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var inputA, inputB, outDir string
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&inputA, "input-a", "", "first calc result JSON")
	fs.StringVar(&inputB, "input-b", "", "second calc result JSON")
	fs.StringVar(&outDir, "output", "out", "output directory")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if inputA == "" || inputB == "" {
		fmt.Fprintln(stderr, "diff requires --input-a and --input-b")
		return 1
	}

	a, err := diff.LoadResult(inputA)
	if err != nil {
		return fail(stderr, err)
	}
	b, err := diff.LoadResult(inputB)
	if err != nil {
		return fail(stderr, err)
	}

	if err := ctx.Err(); err != nil {
		return fail(stderr, err)
	}

	res := diff.Compare(a, b)
	if err := output.WriteJSON(outDir, "diff-result.json", res); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "wrote %s\n", filepath.Join(outDir, "diff-result.json"))
	return 0
}

// readInput loads production lines from a file or stdin.
func readInput(ctx context.Context, path, format string) ([]model.ProductionLine, error) {
	if path == "-" {
		return input.Read(ctx, os.Stdin, input.DelimiterFor("", format))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return input.Read(ctx, f, input.DelimiterFor(path, format))
}

// fail prints an error to stderr and returns the mapped exit code.
func fail(stderr io.Writer, err error) int {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		fmt.Fprintf(stderr, "canceled: %v\n", err)
		return 1
	}
	var ve *model.ValidationError
	var le *model.LineError
	switch {
	case errors.As(err, &ve), errors.As(err, &le):
		fmt.Fprintf(stderr, "validation error: %v\n", err)
		return 2
	default:
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
}
