package plan

import (
	"context"
	"testing"

	"github.com/eurosupply/autoshift/internal/model"
)

func mkLine(country string, dt model.DriveType, personnel int, energy, tax float64) model.ProductionLine {
	return model.ProductionLine{Country: country, DriveType: dt, Personnel: personnel, EnergyCost: energy, TaxCost: tax}
}

func TestPlanPhasesAndOrdering(t *testing.T) {
	// Expensive line (high cost/head -> shutdown) must land in the earliest phase.
	expensive := mkLine("DE", model.DriveICE, 10, 1000, 500) // cost/head=150 -> shutdown
	cheap := mkLine("DE", model.DriveICE, 100, 1000, 500)    // cost/head=15 -> convert
	p := model.Params{Year: 2027, EVRatio: 0.6, EnergyCost: 1.0}
	res, err := Plan(context.Background(), []model.ProductionLine{expensive, cheap}, p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Phases) != 2 {
		t.Fatalf("expected 2 phases (2026,2027), got %d", len(res.Phases))
	}
	if res.Phases[0].Year != 2026 || res.Phases[1].Year != 2027 {
		t.Errorf("phase years: got %d,%d", res.Phases[0].Year, res.Phases[1].Year)
	}
	// expensive (shutdown) in phase 0
	if res.Phases[0].Shutdown != 1 || res.Phases[0].Convert != 0 {
		t.Errorf("phase 0 should hold shutdown, got convert=%d shutdown=%d", res.Phases[0].Convert, res.Phases[0].Shutdown)
	}
	if res.Phases[0].JobChange != -10 || res.Phases[0].Investment != 100 {
		t.Errorf("phase 0 impact: job=%d inv=%g", res.Phases[0].JobChange, res.Phases[0].Investment)
	}
	// cheap (convert) in phase 1
	if res.Phases[1].Convert != 1 || res.Phases[1].Shutdown != 0 {
		t.Errorf("phase 1 should hold convert, got convert=%d shutdown=%d", res.Phases[1].Convert, res.Phases[1].Shutdown)
	}
	if res.Phases[1].JobChange != -15 || res.Phases[1].Investment != 3000 {
		t.Errorf("phase 1 impact: job=%d inv=%g", res.Phases[1].JobChange, res.Phases[1].Investment)
	}
	// cumulative roll-up
	if res.Phases[1].CumulativeJobChange != -25 || res.Phases[1].CumulativeInvestment != 3100 {
		t.Errorf("cumulative: job=%d inv=%g", res.Phases[1].CumulativeJobChange, res.Phases[1].CumulativeInvestment)
	}
	if res.TotalJobChange != -25 || res.TotalInvestment != 3100 {
		t.Errorf("totals: job=%d inv=%g", res.TotalJobChange, res.TotalInvestment)
	}
}

func TestPlanNoActionableLines(t *testing.T) {
	// EV lines are retained -> nothing to schedule.
	lines := []model.ProductionLine{
		mkLine("DE", model.DriveEV, 100, 1000, 500),
		mkLine("FR", model.DriveEV, 50, 800, 300),
	}
	p := model.Params{Year: 2030, EVRatio: 0.6, EnergyCost: 1.0}
	res, err := Plan(context.Background(), lines, p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Phases) != 1 {
		t.Fatalf("expected 1 empty phase, got %d", len(res.Phases))
	}
	if res.Phases[0].Year != 2026 {
		t.Errorf("expected phase year 2026, got %d", res.Phases[0].Year)
	}
	if res.TotalJobChange != 0 || res.TotalInvestment != 0 {
		t.Errorf("expected zero totals, got job=%d inv=%g", res.TotalJobChange, res.TotalInvestment)
	}
}

func TestPlanValidationFails(t *testing.T) {
	p := model.Params{Year: 2036, EVRatio: 0.6, EnergyCost: 1.0}
	_, err := Plan(context.Background(), nil, p)
	if err == nil {
		t.Fatal("expected validation error")
	}
	if _, ok := err.(*model.ValidationError); !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
}

func TestPlanCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lines := []model.ProductionLine{mkLine("DE", model.DriveICE, 100, 1000, 500)}
	p := model.Params{Year: 2030, EVRatio: 0.6, EnergyCost: 1.0}
	_, err := Plan(ctx, lines, p)
	if err == nil {
		t.Fatal("expected cancellation error")
	}
}
