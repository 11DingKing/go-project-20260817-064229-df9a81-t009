package calc

import (
	"context"
	"testing"

	"github.com/eurosupply/autoshift/internal/model"
)

func line(country string, dt model.DriveType, personnel int, energy, tax float64) model.ProductionLine {
	return model.ProductionLine{Country: country, DriveType: dt, Personnel: personnel, EnergyCost: energy, TaxCost: tax}
}

func TestCalcDecisions(t *testing.T) {
	cases := []struct {
		name    string
		ln      model.ProductionLine
		ratio   float64
		want    model.Decision
		wantJob int
		wantInv float64
	}{
		{"ev retained", line("DE", model.DriveEV, 100, 1000, 500), 0.6, model.DecisionRetain, 0, 0},
		{"ice convert", line("DE", model.DriveICE, 100, 1000, 500), 0.6, model.DecisionConvert, -15, 3000},
		{"ice shutdown high cost", line("DE", model.DriveICE, 10, 1000, 500), 0.6, model.DecisionShutdown, -10, 100},
		{"ice retain low ratio", line("DE", model.DriveICE, 100, 1000, 500), 0.3, model.DecisionRetain, 0, 0},
		{"hev convert", line("DE", model.DriveHEV, 100, 0, 0), 0.75, model.DecisionConvert, -10, 2500},
		{"hev retain", line("DE", model.DriveHEV, 100, 0, 0), 0.6, model.DecisionRetain, 0, 0},
	}
	p := model.Params{Year: 2030, EVRatio: 0.6, EnergyCost: 1.0}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p.EVRatio = c.ratio
			res, err := Calculate(context.Background(), []model.ProductionLine{c.ln}, p)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(res.Lines) != 1 {
				t.Fatalf("expected 1 decision, got %d", len(res.Lines))
			}
			ld := res.Lines[0]
			if ld.Decision != c.want {
				t.Errorf("decision: got %s want %s", ld.Decision, c.want)
			}
			if ld.JobChange != c.wantJob {
				t.Errorf("job_change: got %d want %d", ld.JobChange, c.wantJob)
			}
			if ld.Investment != c.wantInv {
				t.Errorf("investment: got %g want %g", ld.Investment, c.wantInv)
			}
		})
	}
}

func TestCalcCountrySummary(t *testing.T) {
	lines := []model.ProductionLine{
		line("Germany", model.DriveICE, 100, 1000, 500), // convert, -15, 3000
		line("Germany", model.DriveEV, 50, 800, 300),    // retain
		line("France", model.DriveICE, 10, 1000, 500),   // shutdown, -10, 100
	}
	p := model.Params{Year: 2030, EVRatio: 0.6, EnergyCost: 1.0}
	res, err := Calculate(context.Background(), lines, p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Summary) != 2 {
		t.Fatalf("expected 2 country summaries, got %d", len(res.Summary))
	}
	// sorted alphabetically: France, Germany
	if res.Summary[0].Country != "France" {
		t.Errorf("expected France first, got %s", res.Summary[0].Country)
	}
	fr := res.Summary[0]
	if fr.Lines != 1 || fr.Shutdown != 1 || fr.JobChange != -10 || fr.Investment != 100 {
		t.Errorf("France summary mismatch: %+v", fr)
	}
	de := res.Summary[1]
	if de.Lines != 2 || de.Convert != 1 || de.Retain != 1 || de.JobChange != -15 || de.Investment != 3000 {
		t.Errorf("Germany summary mismatch: %+v", de)
	}
}

func TestCalcCountryFilter(t *testing.T) {
	lines := []model.ProductionLine{
		line("Germany", model.DriveICE, 100, 1000, 500),
		line("France", model.DriveICE, 100, 1000, 500),
	}
	p := model.Params{Year: 2030, EVRatio: 0.6, EnergyCost: 1.0, Country: "Germany"}
	res, err := Calculate(context.Background(), lines, p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Lines) != 1 {
		t.Fatalf("expected 1 line after filter, got %d", len(res.Lines))
	}
	if res.Lines[0].Line.Country != "Germany" {
		t.Errorf("expected Germany, got %s", res.Lines[0].Line.Country)
	}
	if len(res.Summary) != 1 || res.Summary[0].Country != "Germany" {
		t.Errorf("expected single Germany summary, got %+v", res.Summary)
	}
}

func TestCalcValidationErrors(t *testing.T) {
	p := model.Params{Year: 2036, EVRatio: 0.6, EnergyCost: 1.0}
	_, err := Calculate(context.Background(), nil, p)
	if err == nil {
		t.Fatal("expected validation error for year 2036")
	}
	if _, ok := err.(*model.ValidationError); !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
}

func TestCalcCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancel
	lines := []model.ProductionLine{line("DE", model.DriveICE, 100, 1000, 500)}
	p := model.Params{Year: 2030, EVRatio: 0.6, EnergyCost: 1.0}
	_, err := Calculate(ctx, lines, p)
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if err != context.Canceled {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}
