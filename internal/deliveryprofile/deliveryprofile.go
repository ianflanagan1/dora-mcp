// Package deliveryprofile describes how a made-up service delivers software:
// how often it deploys, how long its changes wait, how often a deployment
// breaks something and how long recovery takes.
package deliveryprofile

import (
	"errors"
	"fmt"
	"math"
)

// Profile is how one made-up service delivers software.
type Profile struct {
	// Name is the service's name.
	Name string
	// Team is the name of the team that owns the service.
	Team string
	// DeploysPerWeekday is the mean number of planned deployments each
	// weekday.
	DeploysPerWeekday float64
	// LeadTimeHours is the median time from commit to production.
	LeadTimeHours float64
	// FailureChance is the chance that a deployment causes an incident.
	FailureChance float64
	// RecoveryHours is the median time from an incident's start to its
	// resolution.
	RecoveryHours float64
}

// ParseProfile checks each measure of a profile and returns it, or returns
// every failure it finds, joined.
func ParseProfile(
	name string,
	team string,
	deploysPerWeekday float64,
	leadTimeHours float64,
	failureChance float64,
	recoveryHours float64,
) (Profile, error) {
	var errs []error
	if name == "" {
		errs = append(errs, errors.New("the name is empty"))
	}
	if team == "" {
		errs = append(errs, errors.New("the team is empty"))
	}
	if !isPositive(deploysPerWeekday) {
		errs = append(errs, fmt.Errorf("deployments per weekday must be above 0, got %v", deploysPerWeekday))
	}
	if !isPositive(leadTimeHours) {
		errs = append(errs, fmt.Errorf("the lead time must be above 0 hours, got %v", leadTimeHours))
	}
	if !(failureChance >= 0 && failureChance <= 1) {
		errs = append(errs, fmt.Errorf("the failure chance must be from 0 to 1, got %v", failureChance))
	}
	if !isPositive(recoveryHours) {
		errs = append(errs, fmt.Errorf("the recovery time must be above 0 hours, got %v", recoveryHours))
	}
	if len(errs) > 0 {
		return Profile{}, fmt.Errorf("profile %q: %w", name, errors.Join(errs...))
	}
	return Profile{
		Name:              name,
		Team:              team,
		DeploysPerWeekday: deploysPerWeekday,
		LeadTimeHours:     leadTimeHours,
		FailureChance:     failureChance,
		RecoveryHours:     recoveryHours,
	}, nil
}

// isPositive reports whether v is a finite number above zero.
func isPositive(v float64) bool {
	return v > 0 && !math.IsInf(v, 1)
}
