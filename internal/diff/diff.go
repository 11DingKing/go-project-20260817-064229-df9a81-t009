// Package diff compares two calc results (representing alternative schemes) and
// reports per-country job and investment deltas, plus totals. It also provides
// loaders for reading a result from a JSON file.
package diff

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"

	"github.com/eurosupply/autoshift/internal/model"
)

// LoadResult reads and decodes a CalcResult from a JSON file path.
func LoadResult(path string) (model.CalcResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.CalcResult{}, fmt.Errorf("read %s: %w", path, err)
	}
	var r model.CalcResult
	if err := json.Unmarshal(data, &r); err != nil {
		return model.CalcResult{}, fmt.Errorf("decode %s: %w", path, err)
	}
	return r, nil
}

// Compare returns the per-country and total deltas of two calc results. A
// country present in only one side still appears with that side's value (and
// zero on the other) so net changes are never hidden.
func Compare(a, b model.CalcResult) model.DiffResult {
	am := indexByCountry(a.Summary)
	bm := indexByCountry(b.Summary)

	countries := make(map[string]struct{}, len(am)+len(bm))
	for c := range am {
		countries[c] = struct{}{}
	}
	for c := range bm {
		countries[c] = struct{}{}
	}

	order := make([]string, 0, len(countries))
	for c := range countries {
		order = append(order, c)
	}
	sort.Strings(order)

	entries := make([]model.DiffEntry, 0, len(order))
	var totalJob int
	var totalInv float64
	for _, c := range order {
		av := am[c]
		bv := bm[c]
		entries = append(entries, model.DiffEntry{
			Country:         c,
			JobChangeDelta:  bv.JobChange - av.JobChange,
			InvestmentDelta: round2(bv.Investment - av.Investment),
		})
		totalJob += bv.JobChange - av.JobChange
		totalInv += bv.Investment - av.Investment
	}
	return model.DiffResult{
		Entries:              entries,
		TotalJobChangeDelta:  totalJob,
		TotalInvestmentDelta: round2(totalInv),
	}
}

func indexByCountry(s []model.CountrySummary) map[string]model.CountrySummary {
	m := make(map[string]model.CountrySummary, len(s))
	for _, c := range s {
		m[c.Country] = c
	}
	return m
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
