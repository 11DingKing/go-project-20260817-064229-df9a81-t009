// Package calc implements the decision engine for the calc subcommand: it
// classifies each production line as convert/retain/shutdown according to the
// target year and EV-ratio threshold, then aggregates per-country job and
// investment impacts.
package calc

import (
	"context"
	"math"
	"sort"

	"github.com/eurosupply/autoshift/internal/input"
	"github.com/eurosupply/autoshift/internal/model"
)

// Engine holds the tunable coefficients so callers (and tests) can override
// thresholds independently of the package-level Defaults.
type Engine struct {
	EVDominantThreshold    float64
	HybridPhaseThreshold   float64
	CostPerHeadThreshold   float64
	ICEConvertJobFactor    float64
	HybridConvertJobFactor float64
	ConvertInvestPerHead   float64
	ShutdownSeveranceHead  float64
	ConvertEnergyShare     float64
}

// Defaults returns an Engine initialised with the realistic model constants.
func Defaults() Engine {
	return Engine{
		EVDominantThreshold:    model.EVDominantThreshold,
		HybridPhaseThreshold:   model.HybridPhaseThreshold,
		CostPerHeadThreshold:   model.CostPerHeadThreshold,
		ICEConvertJobFactor:    model.ICEConvertJobFactor,
		HybridConvertJobFactor: model.HybridConvertJobFactor,
		ConvertInvestPerHead:   model.ConvertInvestPerHead,
		ShutdownSeveranceHead:  model.ShutdownSeveranceHead,
		ConvertEnergyShare:     model.ConvertEnergyShare,
	}
}

// Calculate runs the decision engine over lines for the given params. It
// validates params, filters by country, and produces a deterministic
// (country-sorted) CalcResult. ctx cancellation aborts early.
func Calculate(ctx context.Context, lines []model.ProductionLine, p model.Params) (model.CalcResult, error) {
	return Defaults().Calculate(ctx, lines, p)
}

// Calculate is the method form allowing a customised Engine.
func (e Engine) Calculate(ctx context.Context, lines []model.ProductionLine, p model.Params) (model.CalcResult, error) {
	if err := input.ValidateParams(p); err != nil {
		return model.CalcResult{}, err
	}

	result := model.CalcResult{
		Year:       p.Year,
		EVRatio:    p.EVRatio,
		EnergyCost: p.EnergyCost,
		Country:    p.Country,
		Lines:      make([]model.LineDecision, 0, len(lines)),
	}

	for _, ln := range lines {
		if err := ctx.Err(); err != nil {
			return model.CalcResult{}, err
		}
		if p.Country != "" && ln.Country != p.Country {
			continue
		}
		dec := e.decide(ln, p)
		result.Lines = append(result.Lines, dec)
	}

	result.Summary = e.summarise(result.Lines)
	return result, nil
}

// decide applies the transition rules to a single line.
func (e Engine) decide(ln model.ProductionLine, p model.Params) model.LineDecision {
	ld := model.LineDecision{Line: ln}

	effectiveCost := ln.EnergyCost*p.EnergyCost + ln.TaxCost
	costPerHead := effectiveCost / float64(ln.Personnel)

	switch ln.DriveType {
	case model.DriveEV:
		ld.Decision = model.DecisionRetain

	case model.DriveICE:
		if p.EVRatio >= e.EVDominantThreshold {
			if costPerHead <= e.CostPerHeadThreshold {
				ld.Decision = model.DecisionConvert
			} else {
				ld.Decision = model.DecisionShutdown
			}
		} else {
			ld.Decision = model.DecisionRetain
		}

	case model.DriveHEV:
		if p.EVRatio >= e.HybridPhaseThreshold {
			ld.Decision = model.DecisionConvert
		} else {
			ld.Decision = model.DecisionRetain
		}
	}

	ld.JobChange = e.jobChange(ln, ld.Decision)
	ld.Investment = e.investment(ln, ld.Decision, p)
	return ld
}

func (e Engine) jobChange(ln model.ProductionLine, d model.Decision) int {
	switch d {
	case model.DecisionConvert:
		factor := e.ICEConvertJobFactor
		if ln.DriveType == model.DriveHEV {
			factor = e.HybridConvertJobFactor
		}
		lost := float64(ln.Personnel) * (1 - factor)
		return -int(math.Round(lost))
	case model.DecisionShutdown:
		return -ln.Personnel
	default:
		return 0
	}
}

func (e Engine) investment(ln model.ProductionLine, d model.Decision, p model.Params) float64 {
	switch d {
	case model.DecisionConvert:
		return math.Round(
			(float64(ln.Personnel)*e.ConvertInvestPerHead+
				ln.EnergyCost*p.EnergyCost*e.ConvertEnergyShare)*100,
		) / 100
	case model.DecisionShutdown:
		return math.Round(float64(ln.Personnel)*e.ShutdownSeveranceHead*100) / 100
	default:
		return 0
	}
}

// summarise groups decisions by country, returning a country-sorted slice.
func (e Engine) summarise(lines []model.LineDecision) []model.CountrySummary {
	byCountry := make(map[string]*model.CountrySummary)
	order := make([]string, 0)

	for _, ld := range lines {
		c := ld.Line.Country
		s, ok := byCountry[c]
		if !ok {
			s = &model.CountrySummary{Country: c}
			byCountry[c] = s
			order = append(order, c)
		}
		s.Lines++
		switch ld.Decision {
		case model.DecisionRetain:
			s.Retain++
		case model.DecisionConvert:
			s.Convert++
		case model.DecisionShutdown:
			s.Shutdown++
		}
		s.JobChange += ld.JobChange
		s.Investment += ld.Investment
	}

	sort.Strings(order)
	out := make([]model.CountrySummary, 0, len(order))
	for _, c := range order {
		s := byCountry[c]
		s.Investment = math.Round(s.Investment*100) / 100
		out = append(out, *s)
	}
	return out
}
