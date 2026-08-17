// Package plan turns the calc decisions into a year-by-year transition
// schedule: lines that must convert or shut down are ordered by effective cost
// per head (most expensive first) and spread across batches from BaseYear+1 to
// the target year, with cumulative job and investment roll-ups.
package plan

import (
	"context"
	"math"
	"sort"

	"github.com/eurosupply/autoshift/internal/calc"
	"github.com/eurosupply/autoshift/internal/input"
	"github.com/eurosupply/autoshift/internal/model"
)

// Plan produces a phased PlanResult from the input lines. It reuses the calc
// engine for per-line decisions and only schedules the actionable lines
// (convert/shutdown). ctx cancellation aborts early.
func Plan(ctx context.Context, lines []model.ProductionLine, p model.Params) (model.PlanResult, error) {
	if err := input.ValidateParams(p); err != nil {
		return model.PlanResult{}, err
	}

	eng := calc.Defaults()
	decisions, err := eng.Calculate(ctx, lines, p)
	if err != nil {
		return model.PlanResult{}, err
	}

	actionable := make([]model.LineDecision, 0, len(decisions.Lines))
	for _, ld := range decisions.Lines {
		if err := ctx.Err(); err != nil {
			return model.PlanResult{}, err
		}
		if ld.Decision == model.DecisionConvert || ld.Decision == model.DecisionShutdown {
			actionable = append(actionable, ld)
		}
	}

	sort.SliceStable(actionable, func(i, j int) bool {
		ci := effectivePerHead(actionable[i].Line, p)
		cj := effectivePerHead(actionable[j].Line, p)
		if ci != cj {
			return ci > cj // most expensive first
		}
		// stable tie-break for deterministic output
		if actionable[i].Line.Country != actionable[j].Line.Country {
			return actionable[i].Line.Country < actionable[j].Line.Country
		}
		return actionable[i].Line.Personnel > actionable[j].Line.Personnel
	})

	phases := buildPhases(actionable, p.Year)

	result := model.PlanResult{
		Year:       p.Year,
		EVRatio:    p.EVRatio,
		EnergyCost: p.EnergyCost,
		Country:    p.Country,
		Phases:     phases,
	}
	for _, ph := range phases {
		result.TotalJobChange += ph.JobChange
		result.TotalInvestment += ph.Investment
	}
	result.TotalInvestment = math.Round(result.TotalInvestment*100) / 100
	return result, nil
}

// effectivePerHead is the cost urgency metric used to order transitions.
func effectivePerHead(ln model.ProductionLine, p model.Params) float64 {
	return (ln.EnergyCost*p.EnergyCost + ln.TaxCost) / float64(ln.Personnel)
}

// buildPhases distributes actionable lines across yearly batches.
func buildPhases(actionable []model.LineDecision, targetYear int) []model.PlanPhase {
	phaseYears := phaseYearList(targetYear)
	count := len(actionable)
	if count == 0 {
		// still emit one empty phase so the schedule is never absent
		ph := model.PlanPhase{Year: phaseYears[0]}
		return []model.PlanPhase{ph}
	}

	nPhases := len(phaseYears)
	phases := make([]model.PlanPhase, nPhases)
	for i, y := range phaseYears {
		phases[i].Year = y
	}

	// Round-robin assignment preserving the sorted (cost-desc) order so the
	// most urgent lines land in the earliest phase.
	for i, ld := range actionable {
		idx := i % nPhases
		ph := &phases[idx]
		ph.Lines++
		if ld.Decision == model.DecisionConvert {
			ph.Convert++
		} else if ld.Decision == model.DecisionShutdown {
			ph.Shutdown++
		}
		ph.JobChange += ld.JobChange
		ph.Investment += ld.Investment
	}

	cumJob := 0
	cumInv := 0.0
	for i := range phases {
		cumJob += phases[i].JobChange
		cumInv += phases[i].Investment
		phases[i].CumulativeJobChange = cumJob
		phases[i].CumulativeInvestment = math.Round(cumInv*100) / 100
		phases[i].Investment = math.Round(phases[i].Investment*100) / 100
	}
	return phases
}

// phaseYearList returns the years each batch maps to. When targetYear equals
// BaseYear the single batch is BaseYear; otherwise batches span BaseYear+1 to
// targetYear.
func phaseYearList(targetYear int) []int {
	if targetYear <= model.BaseYear {
		return []int{model.BaseYear}
	}
	years := make([]int, 0, targetYear-model.BaseYear)
	for y := model.BaseYear + 1; y <= targetYear; y++ {
		years = append(years, y)
	}
	return years
}
