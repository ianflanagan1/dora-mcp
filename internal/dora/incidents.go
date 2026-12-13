package dora

import (
	"cmp"
	"fmt"
	"slices"
)

// Severity is how serious an incident is, sev1 being the most serious, or
// AnySeverity to select incidents whatever their severity.
type Severity string

// The severities an incident can have, and AnySeverity.
const (
	AnySeverity Severity = "any"
	Sev1        Severity = "sev1"
	Sev2        Severity = "sev2"
	Sev3        Severity = "sev3"
)

// Status is whether an incident has been resolved.
type Status string

// The statuses incidents can be selected by. AnyStatus selects both.
const (
	AnyStatus Status = "any"
	Open      Status = "open"
	Resolved  Status = "resolved"
)

// Cause is whether a deployment caused an incident.
type Cause string

// The causes incidents can be selected by. AnyCause selects both.
const (
	AnyCause           Cause = "any"
	CausedByDeployment Cause = "deployment"
	CausedByNothing    Cause = "none"
)

// IncidentOrder is the order incidents are listed in.
type IncidentOrder string

// The orders incidents can be listed in.
const (
	IncidentsOldestFirst IncidentOrder = "oldest_first"
	IncidentsNewestFirst IncidentOrder = "newest_first"
	LongestRecovery      IncidentOrder = "longest_recovery"
)

// ParseSeverity parses the name of a severity: sev1, sev2 or sev3.
func ParseSeverity(s string) (Severity, error) {
	switch s {
	case string(Sev1), string(Sev2), string(Sev3):
		return Severity(s), nil
	default:
		return "", fmt.Errorf("must be %s, %s or %s, got %q", Sev1, Sev2, Sev3, s)
	}
}

// ParseStatus parses the name of a status: open or resolved.
func ParseStatus(s string) (Status, error) {
	switch s {
	case string(Open), string(Resolved):
		return Status(s), nil
	default:
		return "", fmt.Errorf("must be %s or %s, got %q", Open, Resolved, s)
	}
}

// ParseCause parses the name of a cause: deployment or none.
func ParseCause(s string) (Cause, error) {
	switch s {
	case string(CausedByDeployment), string(CausedByNothing):
		return Cause(s), nil
	default:
		return "", fmt.Errorf("must be %s or %s, got %q", CausedByDeployment, CausedByNothing, s)
	}
}

// ParseIncidentOrder parses the name of an order incidents can be listed in.
func ParseIncidentOrder(s string) (IncidentOrder, error) {
	switch s {
	case string(IncidentsOldestFirst), string(IncidentsNewestFirst), string(LongestRecovery):
		return IncidentOrder(s), nil
	default:
		return "", fmt.Errorf("must be %s, %s or %s, got %q", IncidentsOldestFirst, IncidentsNewestFirst, LongestRecovery, s)
	}
}

// RecoveryHours returns the hours from the incident's start to its
// resolution, or nil while it is open.
func (i Incident) RecoveryHours() *float64 {
	if i.ResolvedAt == nil {
		return nil
	}
	h := i.ResolvedAt.Sub(i.StartedAt).Hours()
	return &h
}

// SelectIncidents returns the incidents of the severity, status and cause
// given, in the order given.
func SelectIncidents(incidents []Incident, severity Severity, status Status, cause Cause) []Incident {
	return slices.DeleteFunc(slices.Clone(incidents), func(i Incident) bool {
		return !i.hasSeverity(severity) || !i.hasStatus(status) || !i.hasCause(cause)
	})
}

func (i Incident) hasSeverity(severity Severity) bool {
	switch severity {
	case AnySeverity:
		return true
	case Sev1, Sev2, Sev3:
		return i.Severity == string(severity)
	}
	panic(fmt.Sprintf("unknown severity %q", severity))
}

func (i Incident) hasStatus(status Status) bool {
	switch status {
	case AnyStatus:
		return true
	case Open:
		return i.ResolvedAt == nil
	case Resolved:
		return i.ResolvedAt != nil
	}
	panic(fmt.Sprintf("unknown status %q", status))
}

func (i Incident) hasCause(cause Cause) bool {
	switch cause {
	case AnyCause:
		return true
	case CausedByDeployment:
		return i.CausedByDeploymentID != nil
	case CausedByNothing:
		return i.CausedByDeploymentID == nil
	}
	panic(fmt.Sprintf("unknown cause %q", cause))
}

// SortIncidents returns the incidents in the order asked for, leaving the
// given slice as it was. Longest recovery lists resolved incidents, slowest
// first, before open ones, whose recovery time is not yet known. Ties are
// broken by start time, oldest first.
func SortIncidents(incidents []Incident, o IncidentOrder) []Incident {
	sorted := slices.Clone(incidents)
	oldestFirst := func(a Incident, b Incident) int {
		return cmp.Or(a.StartedAt.Compare(b.StartedAt), cmp.Compare(a.ID, b.ID))
	}
	switch o {
	case IncidentsOldestFirst:
		slices.SortStableFunc(sorted, oldestFirst)
	case IncidentsNewestFirst:
		slices.SortStableFunc(sorted, func(a Incident, b Incident) int { return oldestFirst(b, a) })
	case LongestRecovery:
		slices.SortStableFunc(sorted, largestFirst(Incident.RecoveryHours, oldestFirst))
	}
	return sorted
}
