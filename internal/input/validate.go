package input

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/eurosupply/autoshift/internal/model"
)

// ValidateParams checks the user-facing knobs and returns a *ValidationError
// describing the first violation, or nil when everything is in range.
func ValidateParams(p model.Params) error {
	if p.Year < model.BaseYear {
		return &model.ValidationError{Reason: fmt.Sprintf("year must be >= %d", model.BaseYear)}
	}
	if p.Year > model.MaxYear {
		return &model.ValidationError{Reason: fmt.Sprintf("year must be <= %d", model.MaxYear)}
	}
	if p.EVRatio < 0 || p.EVRatio > 1 {
		return &model.ValidationError{Reason: "ev-ratio must be between 0 and 1"}
	}
	if p.EnergyCost < 0 {
		return &model.ValidationError{Reason: "energy-cost must be non-negative"}
	}
	return nil
}

// parseInt parses a stripped integer string with a clear error message.
func parseInt(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("empty value")
	}
	v, err := strconv.Atoi(strings.ReplaceAll(s, ",", ""))
	if err != nil {
		return 0, err
	}
	return v, nil
}

// parseFloat parses a stripped float string with a clear error message.
func parseFloat(s string) (float64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty value")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	return v, nil
}
