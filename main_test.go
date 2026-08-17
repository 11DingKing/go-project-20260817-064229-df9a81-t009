package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempCSV(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

const sampleCSV = "country,drive_type,personnel,energy_cost,tax_cost\n" +
	"Germany,ICE,100,1000,500\n" +
	"France,ICE,10,1000,500\n" +
	"Italy,EV,50,800,300\n"

func TestCLICalcEndToEnd(t *testing.T) {
	dir := t.TempDir()
	in := writeTempCSV(t, dir, "lines.csv", sampleCSV)
	out := filepath.Join(dir, "out")
	code := run([]string{"calc", "--input", in, "--output", out, "--year", "2030", "--ev-ratio", "0.6", "--energy-cost", "1.0"}, new(bytes.Buffer), new(bytes.Buffer))
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	data, err := os.ReadFile(filepath.Join(out, "calc-result.json"))
	if err != nil {
		t.Fatalf("read result: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "Germany") || !strings.Contains(s, "convert") || !strings.Contains(s, "shutdown") {
		t.Errorf("result missing expected fields: %s", s)
	}
}

func TestCLIValidationExitCode(t *testing.T) {
	dir := t.TempDir()
	in := writeTempCSV(t, dir, "lines.csv", sampleCSV)
	var stderr bytes.Buffer
	code := run([]string{"calc", "--input", in, "--output", filepath.Join(dir, "out"), "--year", "2036", "--ev-ratio", "0.6"}, new(bytes.Buffer), &stderr)
	if code != 2 {
		t.Fatalf("expected exit 2 for year>2035, got %d", code)
	}
	if !strings.Contains(stderr.String(), "validation") {
		t.Errorf("stderr should mention validation: %s", stderr.String())
	}
}

func TestCLIBadDataExitCode(t *testing.T) {
	dir := t.TempDir()
	bad := "country,drive_type,personnel,energy_cost,tax_cost\n" +
		"Germany,ICE,bad,1000,500\n"
	in := writeTempCSV(t, dir, "lines.csv", bad)
	var stderr bytes.Buffer
	code := run([]string{"calc", "--input", in, "--output", filepath.Join(dir, "out"), "--year", "2030", "--ev-ratio", "0.6"}, new(bytes.Buffer), &stderr)
	if code != 2 {
		t.Fatalf("expected exit 2 for bad data, got %d", code)
	}
	if !strings.Contains(stderr.String(), "line") {
		t.Errorf("stderr should mention line number: %s", stderr.String())
	}
}

func TestCLIDiffEndToEnd(t *testing.T) {
	dir := t.TempDir()
	in := writeTempCSV(t, dir, "lines.csv", sampleCSV)
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	// scheme A: high EV ratio drives more shutdowns
	if code := run([]string{"calc", "--input", in, "--output", outA, "--year", "2030", "--ev-ratio", "0.6", "--energy-cost", "1.0"}, new(bytes.Buffer), new(bytes.Buffer)); code != 0 {
		t.Fatalf("calc A exit %d", code)
	}
	// scheme B: low EV ratio keeps lines, lower investment
	if code := run([]string{"calc", "--input", in, "--output", outB, "--year", "2030", "--ev-ratio", "0.3", "--energy-cost", "1.0"}, new(bytes.Buffer), new(bytes.Buffer)); code != 0 {
		t.Fatalf("calc B exit %d", code)
	}
	diffOut := filepath.Join(dir, "diff")
	code := run([]string{"diff", "--input-a", filepath.Join(outA, "calc-result.json"), "--input-b", filepath.Join(outB, "calc-result.json"), "--output", diffOut}, new(bytes.Buffer), new(bytes.Buffer))
	if code != 0 {
		t.Fatalf("diff exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(diffOut, "diff-result.json")); err != nil {
		t.Fatalf("diff result missing: %v", err)
	}
}

func TestCLINoArgsPrintsUsage(t *testing.T) {
	var stderr bytes.Buffer
	code := run([]string{}, new(bytes.Buffer), &stderr)
	if code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "Subcommands") {
		t.Errorf("expected usage text: %s", stderr.String())
	}
}
