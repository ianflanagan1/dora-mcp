package dora

import (
	"fmt"
	"maps"
	"slices"
)

// IncidentGrouping is what incidents are grouped by when they are summarised.
type IncidentGrouping string

// The groupings incidents can be summarised by.
const (
	IncidentsByService  IncidentGrouping = "service"
	IncidentsByTeam     IncidentGrouping = "team"
	IncidentsBySeverity IncidentGrouping = "severity"
)

// ParseIncidentGrouping parses the name of a grouping of incidents.
func ParseIncidentGrouping(s string) (IncidentGrouping, error) {
	switch s {
	case string(IncidentsByService), string(IncidentsByTeam), string(IncidentsBySeverity):
		return IncidentGrouping(s), nil
	default:
		return "", fmt.Errorf("must be %s, %s or %s, got %q", IncidentsByService, IncidentsByTeam, IncidentsBySeverity, s)
	}
}

// IncidentGroup summarises the incidents of one service, team or severity.
type IncidentGroup struct {
	Name                string   `json:"name" jsonschema:"the service, team or severity"`
	Incidents           int      `json:"incidents" jsonschema:"number of incidents"`
	Open                int      `json:"open" jsonschema:"number still open"`
	CausedByDeployment  int      `json:"caused_by_deployment" jsonschema:"number a deployment caused; the rest had another cause, such as an infrastructure outage"`
	RecoveryMedianHours *float64 `json:"recovery_median_hours" jsonschema:"median hours from start to resolution of the resolved ones"`
}

// SummariseIncidents summarises the incidents of each group, ordered by name.
// Every group is listed, including those with no incidents: every severity,
// or every service or team among services.
func SummariseIncidents(services []Service, by IncidentGrouping, incidents []Incident) []IncidentGroup {
	groupOf, names := incidentGroups(services, by)
	byGroup := map[string][]Incident{}
	for _, i := range incidents {
		byGroup[groupOf(i)] = append(byGroup[groupOf(i)], i)
	}
	groups := []IncidentGroup{}
	for _, name := range names {
		groups = append(groups, summariseGroup(name, byGroup[name]))
	}
	return groups
}

// incidentGroups returns the group each incident falls into under the
// grouping, and the names of every group.
func incidentGroups(services []Service, by IncidentGrouping) (func(Incident) string, []string) {
	switch by {
	case IncidentsBySeverity:
		return func(i Incident) string { return i.Severity }, []string{string(Sev1), string(Sev2), string(Sev3)}
	case IncidentsByService:
		return serviceGroups(services, GroupByService)
	case IncidentsByTeam:
		return serviceGroups(services, GroupByTeam)
	}
	panic(fmt.Sprintf("unknown incident grouping %q", by))
}

// serviceGroups returns the group each incident falls into by its service,
// and the names of every group the services fall into.
func serviceGroups(services []Service, by Grouping) (func(Incident) string, []string) {
	serviceGroup := map[string]string{}
	for _, s := range services {
		serviceGroup[s.Name] = s.groupName(by)
	}
	return func(i Incident) string { return serviceGroup[i.Service] }, slices.Compact(slices.Sorted(maps.Values(serviceGroup)))
}

func summariseGroup(name string, incidents []Incident) IncidentGroup {
	var recoveryTimes []float64
	open, causedByDeployment := 0, 0
	for _, i := range incidents {
		if i.CausedByDeploymentID != nil {
			causedByDeployment++
		}
		if r := i.RecoveryHours(); r != nil {
			recoveryTimes = append(recoveryTimes, *r)
		} else {
			open++
		}
	}
	return IncidentGroup{
		Name:                name,
		Incidents:           len(incidents),
		Open:                open,
		CausedByDeployment:  causedByDeployment,
		RecoveryMedianHours: percentile(recoveryTimes, 50),
	}
}
