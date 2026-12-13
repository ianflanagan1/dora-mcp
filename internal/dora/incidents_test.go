package dora_test

import (
	"slices"
	"testing"

	"github.com/ianflanagan1/dora-mcp/internal/dora"
)

func sampleIncidents() []dora.Incident {
	return []dora.Incident{
		{
			ID: 1, Service: "", CausedByDeploymentID: new(int64(1)), Severity: "sev2", Title: "",
			StartedAt: at("2026-03-02T10:00:00Z"), ResolvedAt: new(at("2026-03-02T13:00:00Z")),
		},
		{
			ID: 2, Service: "", CausedByDeploymentID: nil, Severity: "sev3", Title: "",
			StartedAt: at("2026-03-03T10:00:00Z"), ResolvedAt: nil,
		},
		{
			ID: 3, Service: "", CausedByDeploymentID: new(int64(2)), Severity: "sev1", Title: "",
			StartedAt: at("2026-03-04T10:00:00Z"), ResolvedAt: new(at("2026-03-04T18:00:00Z")),
		},
		{
			ID: 4, Service: "", CausedByDeploymentID: new(int64(3)), Severity: "sev2", Title: "",
			StartedAt: at("2026-03-05T10:00:00Z"), ResolvedAt: nil,
		},
	}
}

func incidentIDs(incidents []dora.Incident) []int64 {
	ids := []int64{}
	for _, i := range incidents {
		ids = append(ids, i.ID)
	}
	return ids
}

func TestIncidentsAreSelectedBySeverityStatusAndCause(t *testing.T) {
	for _, tc := range []struct {
		name     string
		severity dora.Severity
		status   dora.Status
		cause    dora.Cause
		want     []int64
	}{
		{"an empty filter selects every incident", dora.AnySeverity, dora.AnyStatus, dora.AnyCause, []int64{1, 2, 3, 4}},
		{"a severity selects only that severity", dora.Sev2, dora.AnyStatus, dora.AnyCause, []int64{1, 4}},
		{"open selects the unresolved", dora.AnySeverity, dora.Open, dora.AnyCause, []int64{2, 4}},
		{"resolved selects the resolved", dora.AnySeverity, dora.Resolved, dora.AnyCause, []int64{1, 3}},
		{"a deployment cause selects those a deployment caused", dora.AnySeverity, dora.AnyStatus, dora.CausedByDeployment, []int64{1, 3, 4}},
		{"no cause selects those no deployment caused", dora.AnySeverity, dora.AnyStatus, dora.CausedByNothing, []int64{2}},
		{"the conditions combine", dora.Sev2, dora.Open, dora.AnyCause, []int64{4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := incidentIDs(dora.SelectIncidents(sampleIncidents(), tc.severity, tc.status, tc.cause)); !slices.Equal(got, tc.want) {
				t.Errorf("ids = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIncidentsAreSortedOldestFirstUnlessAskedOtherwise(t *testing.T) {
	sample := sampleIncidents()
	shuffled := []dora.Incident{sample[2], sample[0], sample[3], sample[1]}

	if got := incidentIDs(dora.SortIncidents(shuffled, dora.IncidentsOldestFirst)); !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Errorf("oldest first = %v", got)
	}
	if got := incidentIDs(dora.SortIncidents(shuffled, dora.IncidentsNewestFirst)); !slices.Equal(got, []int64{4, 3, 2, 1}) {
		t.Errorf("newest first = %v", got)
	}
}

func TestLongestRecoveryPutsTheSlowestResolvedFirstAndOpenIncidentsLast(t *testing.T) {
	got := incidentIDs(dora.SortIncidents(sampleIncidents(), dora.LongestRecovery))

	if want := []int64{3, 1, 2, 4}; !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestSortingLeavesTheGivenIncidentsInTheirOrder(t *testing.T) {
	given := slices.Clone(sampleIncidents())
	dora.SortIncidents(given, dora.IncidentsNewestFirst)

	if got := incidentIDs(given); !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Errorf("given incidents reordered to %v", got)
	}
}

func TestRecoveryTimeIsHoursFromStartToResolutionAndAbsentWhileOpen(t *testing.T) {
	assertFloat(t, "recovery", sampleIncidents()[2].RecoveryHours(), 8)
	if got := sampleIncidents()[1].RecoveryHours(); got != nil {
		t.Errorf("open incident recovery = %v, want nil", *got)
	}
}

func TestIncidentChoicesAreParsedFromTheirNamesAndUnknownNamesAreRefused(t *testing.T) {
	if got, err := dora.ParseSeverity("sev1"); err != nil {
		t.Errorf("ParseSeverity(sev1): %v", err)
	} else if got != dora.Sev1 {
		t.Errorf("ParseSeverity(sev1) = %q, want sev1", got)
	}
	if got, err := dora.ParseStatus("open"); err != nil {
		t.Errorf("ParseStatus(open): %v", err)
	} else if got != dora.Open {
		t.Errorf("ParseStatus(open) = %q, want open", got)
	}
	if got, err := dora.ParseCause("none"); err != nil {
		t.Errorf("ParseCause(none): %v", err)
	} else if got != dora.CausedByNothing {
		t.Errorf("ParseCause(none) = %q, want none", got)
	}
	if got, err := dora.ParseIncidentOrder("longest_recovery"); err != nil {
		t.Errorf("ParseIncidentOrder(longest_recovery): %v", err)
	} else if got != dora.LongestRecovery {
		t.Errorf("ParseIncidentOrder(longest_recovery) = %q, want longest_recovery", got)
	}
	if _, err := dora.ParseSeverity("any"); err == nil {
		t.Error("ParseSeverity(any) succeeded, want an error")
	}
	if _, err := dora.ParseStatus("any"); err == nil {
		t.Error("ParseStatus(any) succeeded, want an error")
	}
	if _, err := dora.ParseCause("any"); err == nil {
		t.Error("ParseCause(any) succeeded, want an error")
	}
	if _, err := dora.ParseIncidentOrder("random"); err == nil {
		t.Error("ParseIncidentOrder(random) succeeded, want an error")
	}
}
