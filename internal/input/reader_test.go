package input

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eurosupply/autoshift/internal/model"
)

func TestReadCSV(t *testing.T) {
	data := "country,drive_type,personnel,energy_cost,tax_cost\n" +
		"Germany,ICE,100,1000,500\n" +
		"France,EV,50,800,300\n"
	lines, err := Read(context.Background(), strings.NewReader(data), ',')
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].Country != "Germany" || lines[0].DriveType != model.DriveICE || lines[0].Personnel != 100 {
		t.Errorf("line 0 mismatch: %+v", lines[0])
	}
	if lines[1].DriveType != model.DriveEV {
		t.Errorf("line 1 drive mismatch: %+v", lines[1])
	}
}

func TestReadTSVAndAliases(t *testing.T) {
	data := "所在国\t驱动类型\t人员数\t能耗\t税费\n" +
		"Italy\t混合\t40\t600\t200\n"
	lines, err := Read(context.Background(), strings.NewReader(data), '\t')
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}
	if lines[0].Country != "Italy" || lines[0].DriveType != model.DriveHEV || lines[0].Personnel != 40 {
		t.Errorf("alias parse mismatch: %+v", lines[0])
	}
}

func TestReadMissingColumn(t *testing.T) {
	data := "country,drive_type,personnel,energy_cost\n" + // tax_cost missing
		"Germany,ICE,100,1000\n"
	_, err := Read(context.Background(), strings.NewReader(data), ',')
	if err == nil {
		t.Fatal("expected error for missing column")
	}
	le, ok := err.(*model.LineError)
	if !ok {
		t.Fatalf("expected *model.LineError, got %T", err)
	}
	if le.LineNo != 1 {
		t.Errorf("expected line 1, got %d", le.LineNo)
	}
	if !strings.Contains(le.Reason, "tax_cost") {
		t.Errorf("expected reason to mention tax_cost, got %q", le.Reason)
	}
}

func TestReadBadPersonnelReportsLineNumber(t *testing.T) {
	data := "country,drive_type,personnel,energy_cost,tax_cost\n" +
		"Germany,ICE,100,1000,500\n" +
		"France,ICE,notanumber,800,300\n"
	_, err := Read(context.Background(), strings.NewReader(data), ',')
	if err == nil {
		t.Fatal("expected error for bad personnel")
	}
	le, ok := err.(*model.LineError)
	if !ok {
		t.Fatalf("expected *model.LineError, got %T", err)
	}
	if le.LineNo != 3 { // header=1, first data=2, offending=3
		t.Errorf("expected line 3, got %d", le.LineNo)
	}
}

func TestReadFromStdinBytes(t *testing.T) {
	data := []byte("country,drive_type,personnel,energy_cost,tax_cost\nSpain,EV,20,100,50\n")
	lines, err := Read(context.Background(), bytes.NewReader(data), DelimiterFor("", "auto"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(lines) != 1 || lines[0].Country != "Spain" {
		t.Errorf("stdin parse mismatch: %+v", lines)
	}
}

func TestReadFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lines.csv")
	content := "country,drive_type,personnel,energy_cost,tax_cost\nPoland,ICE,30,400,100\n"
	if err := writeFile(path, content); err != nil {
		t.Fatalf("setup: %v", err)
	}
	lines, err := ReadFile(context.Background(), path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(lines) != 1 || lines[0].Country != "Poland" {
		t.Errorf("ReadFile mismatch: %+v", lines)
	}
}

func TestValidateParamsBoundaries(t *testing.T) {
	cases := []struct {
		name string
		p    model.Params
		ok   bool
	}{
		{"valid", model.Params{Year: 2030, EVRatio: 0.6, EnergyCost: 1.2}, true},
		{"year too late", model.Params{Year: 2036, EVRatio: 0.5, EnergyCost: 1}, false},
		{"ratio too high", model.Params{Year: 2030, EVRatio: 1.5, EnergyCost: 1}, false},
		{"ratio negative", model.Params{Year: 2030, EVRatio: -0.1, EnergyCost: 1}, false},
		{"energy negative", model.Params{Year: 2030, EVRatio: 0.5, EnergyCost: -1}, false},
		{"year boundary max", model.Params{Year: 2035, EVRatio: 1.0, EnergyCost: 0}, true},
		{"year too early", model.Params{Year: 2024, EVRatio: 0.5, EnergyCost: 1}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateParams(c.p)
			if c.ok && err != nil {
				t.Errorf("expected ok, got %v", err)
			}
			if !c.ok && err == nil {
				t.Errorf("expected error for %v", c.p)
			}
		})
	}
}

func writeFile(path, content string) error {
	return osWriteFile(path, []byte(content))
}
