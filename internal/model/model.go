// Package model defines the domain types shared across the autoshift
// calculation pipeline: production lines, decisions, per-country summaries,
// phased plans, plan diffs, processing parameters and structured errors.
package model

import "fmt"

// DriveType identifies the propulsion technology of a production line.
type DriveType string

const (
	DriveICE DriveType = "ICE" // internal combustion engine
	DriveHEV DriveType = "HEV" // hybrid electric
	DriveEV  DriveType = "EV"  // battery electric
)

// Decision is the fate assigned to a line for the target year.
type Decision string

const (
	DecisionRetain   Decision = "retain"   // keep operating as-is
	DecisionConvert  Decision = "convert"  // retool towards EV production
	DecisionShutdown Decision = "shutdown" // cease production
	DecisionNoAction Decision = "noaction" // outside filter / no transition needed
)

// ProductionLine is a single factory line read from the input file.
type ProductionLine struct {
	Country    string    `json:"country"`
	DriveType  DriveType `json:"drive_type"`
	Personnel  int       `json:"personnel"`
	EnergyCost float64   `json:"energy_cost"`
	TaxCost    float64   `json:"tax_cost"`
}

// Params bundles the user-supplied calculation knobs.
type Params struct {
	Year       int     // target transition year, must be <= MaxYear
	EVRatio    float64 // projected EV penetration in [0,1]
	EnergyCost float64 // energy cost scaling multiplier (>= 0)
	Country    string  // optional country filter, empty == all
}

// Calculation thresholds and conversion coefficients. They are exported as
// configurable fields on the Engine so tests can exercise boundary cases,
// but the package-level Defaults mirror realistic European-supply values.
const (
	MaxYear = 2035

	EVDominantThreshold  = 0.50 // EV share at/above which ICE must transition
	HybridPhaseThreshold = 0.70 // EV share at/above which hybrid must transition

	CostPerHeadThreshold = 50.0 // €1000/head above which conversion is unviable

	ICEConvertJobFactor    = 0.85 // retained headcount fraction after ICE→EV
	HybridConvertJobFactor = 0.90 // retained headcount fraction after HEV→EV

	ConvertInvestPerHead  = 25.0 // €1000 retooling investment per head
	ShutdownSeveranceHead = 10.0 // €1000 severance per head
	ConvertEnergyShare    = 0.50 // share of effective energy cost added to investment

	BaseYear = 2025 // earliest schedule year
)

// LineDecision records the outcome for one line plus its economic impact.
type LineDecision struct {
	Line       ProductionLine `json:"line"`
	Decision   Decision       `json:"decision"`
	JobChange  int            `json:"job_change"`
	Investment float64        `json:"investment"`
}

// CountrySummary aggregates decisions and impacts for one country.
type CountrySummary struct {
	Country    string  `json:"country"`
	Lines      int     `json:"lines"`
	Retain     int     `json:"retain"`
	Convert    int     `json:"convert"`
	Shutdown   int     `json:"shutdown"`
	JobChange  int     `json:"job_change"`
	Investment float64 `json:"investment"`
}

// CalcResult is the structured output of the calc subcommand.
type CalcResult struct {
	Year       int              `json:"year"`
	EVRatio    float64          `json:"ev_ratio"`
	EnergyCost float64          `json:"energy_cost"`
	Country    string           `json:"country,omitempty"`
	Lines      []LineDecision   `json:"lines"`
	Summary    []CountrySummary `json:"summary"`
}

// PlanPhase is one yearly batch of the transition schedule.
type PlanPhase struct {
	Year                 int     `json:"year"`
	Lines                int     `json:"lines"`
	Convert              int     `json:"convert"`
	Shutdown             int     `json:"shutdown"`
	JobChange            int     `json:"job_change"`
	Investment           float64 `json:"investment"`
	CumulativeJobChange  int     `json:"cumulative_job_change"`
	CumulativeInvestment float64 `json:"cumulative_investment"`
}

// PlanResult is the structured output of the plan subcommand.
type PlanResult struct {
	Year            int         `json:"year"`
	EVRatio         float64     `json:"ev_ratio"`
	EnergyCost      float64     `json:"energy_cost"`
	Country         string      `json:"country,omitempty"`
	Phases          []PlanPhase `json:"phases"`
	TotalJobChange  int         `json:"total_job_change"`
	TotalInvestment float64     `json:"total_investment"`
}

// DiffEntry is the per-country delta between two results.
type DiffEntry struct {
	Country         string  `json:"country"`
	JobChangeDelta  int     `json:"job_change_delta"`
	InvestmentDelta float64 `json:"investment_delta"`
}

// DiffResult is the structured output of the diff subcommand.
type DiffResult struct {
	Entries              []DiffEntry `json:"countries"`
	TotalJobChangeDelta  int         `json:"total_job_change_delta"`
	TotalInvestmentDelta float64     `json:"total_investment_delta"`
}

// LineError carries a 1-based input row number and a human reason. It is
// returned for data-level problems (bad columns, out-of-range values).
type LineError struct {
	LineNo int
	Reason string
}

func (e *LineError) Error() string {
	return fmt.Sprintf("line %d: %s", e.LineNo, e.Reason)
}

// ValidationError signals a bad command-line parameter with no associated row.
type ValidationError struct {
	Reason string
}

func (e *ValidationError) Error() string { return e.Reason }
