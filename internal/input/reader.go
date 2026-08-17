// Package input reads and parses UTF-8 CSV/TSV production-line files into
// validated model.ProductionLine values, mapping header aliases and reporting
// row-accurate errors for missing columns or malformed values.
package input

import (
	"bufio"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/eurosupply/autoshift/internal/model"
)

// requiredColumns lists the canonical header names a file must provide.
var requiredColumns = []string{"country", "drive_type", "personnel", "energy_cost", "tax_cost"}

// headerAliases maps lowercased header text to a canonical column name.
var headerAliases = map[string]string{
	"country":     "country",
	"所在国":         "country",
	"nation":      "country",
	"drive_type":  "drive_type",
	"驱动类型":        "drive_type",
	"drive":       "drive_type",
	"personnel":   "personnel",
	"人员数":         "personnel",
	"headcount":   "personnel",
	"energy_cost": "energy_cost",
	"能耗":          "energy_cost",
	"energy":      "energy_cost",
	"tax_cost":    "tax_cost",
	"税费":          "tax_cost",
	"tax":         "tax_cost",
}

// driveAliases maps lowercased drive values to a canonical DriveType.
var driveAliases = map[string]model.DriveType{
	"ice":        model.DriveICE,
	"内燃机":        model.DriveICE,
	"combustion": model.DriveICE,
	"hev":        model.DriveHEV,
	"hybrid":     model.DriveHEV,
	"混合":         model.DriveHEV,
	"混合动力":       model.DriveHEV,
	"ev":         model.DriveEV,
	"bev":        model.DriveEV,
	"纯电":         model.DriveEV,
	"electric":   model.DriveEV,
}

// DetectDelimiter picks the field separator from the file extension.
func DetectDelimiter(name string) rune {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".tsv", ".tab":
		return '\t'
	default:
		return ','
	}
}

// DelimiterFor resolves the separator from an explicit format ("csv"/"tsv",
// any other value means auto) falling back to extension detection.
func DelimiterFor(path, format string) rune {
	switch strings.ToLower(format) {
	case "tsv":
		return '\t'
	case "csv":
		return ','
	default:
		return DetectDelimiter(path)
	}
}

// Read parses records from r using delim into validated production lines.
// It honours ctx cancellation and returns *model.LineError for the first
// offending data row.
func Read(ctx context.Context, r io.Reader, delim rune) ([]model.ProductionLine, error) {
	reader := csv.NewReader(r)
	reader.Comma = delim
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = false

	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}

	index, err := mapHeader(header)
	if err != nil {
		return nil, err
	}

	lines := make([]model.ProductionLine, 0, 16)
	rowNo := 1 // header is row 1
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read row: %w", err)
		}
		rowNo++

		line, lerr := parseRecord(record, index, rowNo)
		if lerr != nil {
			return nil, lerr
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return nil, &model.LineError{LineNo: 1, Reason: "no data rows"}
	}
	return lines, nil
}

// mapHeader validates that every required column is present and returns a map
// from canonical name to record index.
func mapHeader(header []string) (map[string]int, error) {
	index := make(map[string]int, len(header))
	for i, h := range header {
		key := strings.ToLower(strings.TrimSpace(h))
		canonical, ok := headerAliases[key]
		if !ok {
			continue
		}
		if _, exists := index[canonical]; !exists {
			index[canonical] = i
		}
	}

	missing := make([]string, 0)
	for _, col := range requiredColumns {
		if _, ok := index[col]; !ok {
			missing = append(missing, col)
		}
	}
	if len(missing) > 0 {
		return nil, &model.LineError{
			LineNo: 1,
			Reason: "missing required column(s): " + strings.Join(missing, ", "),
		}
	}
	return index, nil
}

// parseRecord converts one CSV record into a validated ProductionLine.
func parseRecord(record []string, index map[string]int, rowNo int) (model.ProductionLine, error) {
	get := func(col string) string {
		if i, ok := index[col]; ok && i < len(record) {
			return strings.TrimSpace(record[i])
		}
		return ""
	}

	var line model.ProductionLine

	line.Country = get("country")
	if line.Country == "" {
		return line, &model.LineError{LineNo: rowNo, Reason: "empty country"}
	}

	drive, ok := driveAliases[strings.ToLower(get("drive_type"))]
	if !ok {
		return line, &model.LineError{LineNo: rowNo, Reason: "unknown drive_type: " + get("drive_type")}
	}
	line.DriveType = drive

	personnel, err := parseInt(get("personnel"))
	if err != nil {
		return line, &model.LineError{LineNo: rowNo, Reason: "invalid personnel: " + err.Error()}
	}
	if personnel <= 0 {
		return line, &model.LineError{LineNo: rowNo, Reason: "personnel must be positive"}
	}
	line.Personnel = personnel

	energy, err := parseFloat(get("energy_cost"))
	if err != nil {
		return line, &model.LineError{LineNo: rowNo, Reason: "invalid energy_cost: " + err.Error()}
	}
	if energy < 0 {
		return line, &model.LineError{LineNo: rowNo, Reason: "energy_cost must be non-negative"}
	}
	line.EnergyCost = energy

	tax, err := parseFloat(get("tax_cost"))
	if err != nil {
		return line, &model.LineError{LineNo: rowNo, Reason: "invalid tax_cost: " + err.Error()}
	}
	if tax < 0 {
		return line, &model.LineError{LineNo: rowNo, Reason: "tax_cost must be non-negative"}
	}
	line.TaxCost = tax

	return line, nil
}

// ReadFile opens path, detects its delimiter and delegates to Read.
func ReadFile(ctx context.Context, path string) ([]model.ProductionLine, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Read(ctx, f, DetectDelimiter(path))
}

// NewReader exposes a buffered reader for callers that stream stdin.
func NewReader(r io.Reader) *bufio.Reader {
	return bufio.NewReader(r)
}
