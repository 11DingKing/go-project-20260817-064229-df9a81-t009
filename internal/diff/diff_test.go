package diff

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eurosupply/autoshift/internal/model"
)

func sum(country string, job int, inv float64) model.CountrySummary {
	return model.CountrySummary{Country: country, JobChange: job, Investment: inv}
}

func TestCompareBasic(t *testing.T) {
	a := model.CalcResult{Summary: []model.CountrySummary{sum("Germany", -15, 3000)}}
	b := model.CalcResult{Summary: []model.CountrySummary{sum("Germany", -30, 6000)}}
	d := Compare(a, b)
	if len(d.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(d.Entries))
	}
	if d.Entries[0].Country != "Germany" {
		t.Errorf("country: got %s", d.Entries[0].Country)
	}
	if d.Entries[0].JobChangeDelta != -15 {
		t.Errorf("job delta: got %d", d.Entries[0].JobChangeDelta)
	}
	if d.Entries[0].InvestmentDelta != 3000 {
		t.Errorf("inv delta: got %g", d.Entries[0].InvestmentDelta)
	}
	if d.TotalJobChangeDelta != -15 || d.TotalInvestmentDelta != 3000 {
		t.Errorf("totals: job=%d inv=%g", d.TotalJobChangeDelta, d.TotalInvestmentDelta)
	}
}

func TestCompareMissingCountryOnOneSide(t *testing.T) {
	a := model.CalcResult{Summary: []model.CountrySummary{sum("Germany", -10, 1000)}}
	b := model.CalcResult{Summary: []model.CountrySummary{
		sum("Germany", -10, 1000),
		sum("France", -20, 500),
	}}
	d := Compare(a, b)
	// France appears with b's values since a has none.
	found := false
	for _, e := range d.Entries {
		if e.Country == "France" {
			found = true
			if e.JobChangeDelta != -20 || e.InvestmentDelta != 500 {
				t.Errorf("France delta: job=%d inv=%g", e.JobChangeDelta, e.InvestmentDelta)
			}
		}
	}
	if !found {
		t.Error("France missing from diff entries")
	}
	if d.TotalJobChangeDelta != -20 || d.TotalInvestmentDelta != 500 {
		t.Errorf("totals: job=%d inv=%g", d.TotalJobChangeDelta, d.TotalInvestmentDelta)
	}
}

func TestLoadResultRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calc.json")
	original := model.CalcResult{
		Year:    2030,
		EVRatio: 0.6,
		Summary: []model.CountrySummary{sum("Italy", -8, 250)},
	}
	data, err := jsonMarshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	loaded, err := LoadResult(path)
	if err != nil {
		t.Fatalf("LoadResult: %v", err)
	}
	if loaded.Year != 2030 || len(loaded.Summary) != 1 || loaded.Summary[0].Country != "Italy" {
		t.Errorf("round-trip mismatch: %+v", loaded)
	}
}

func TestLoadResultMissingFile(t *testing.T) {
	_, err := LoadResult(filepath.Join(t.TempDir(), "nope.json"))
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestCompareNegativeDeltaRounding(t *testing.T) {
	// Scheme a invests more than b, so investment deltas (b-a) are negative.
	// round2 must round half-away-from-zero, not truncate toward zero.
	a := model.CalcResult{Summary: []model.CountrySummary{
		{Country: "Germany", JobChange: -15, Investment: 3000},
		{Country: "France", JobChange: -10, Investment: 100},
	}}
	b := model.CalcResult{Summary: []model.CountrySummary{
		{Country: "Germany", JobChange: 0, Investment: 0},
		{Country: "France", JobChange: 0, Investment: 0},
	}}
	d := Compare(a, b)
	want := map[string]struct {
		job int
		inv float64
	}{
		"Germany": {15, -3000},
		"France":  {10, -100},
	}
	for _, e := range d.Entries {
		w, ok := want[e.Country]
		if !ok {
			t.Errorf("unexpected country %s", e.Country)
			continue
		}
		if e.JobChangeDelta != w.job {
			t.Errorf("%s job delta: got %d want %d", e.Country, e.JobChangeDelta, w.job)
		}
		if e.InvestmentDelta != w.inv {
			t.Errorf("%s inv delta: got %g want %g", e.Country, e.InvestmentDelta, w.inv)
		}
	}
	if d.TotalJobChangeDelta != 25 {
		t.Errorf("total job: got %d want 25", d.TotalJobChangeDelta)
	}
	if d.TotalInvestmentDelta != -3100 {
		t.Errorf("total inv: got %g want -3100", d.TotalInvestmentDelta)
	}
}
