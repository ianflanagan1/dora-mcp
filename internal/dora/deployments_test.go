package dora_test

import (
	"slices"
	"testing"

	"github.com/ianflanagan1/dora-mcp/internal/dora"
)

func change(deploymentID int64, committedAt string) dora.Change {
	return dora.Change{ID: 0, DeploymentID: deploymentID, SHA: "", CommittedAt: at(committedAt)}
}

// summaries has deployment 1 ship two changes and cause two incidents,
// deployment 2 ship one change and cause nothing, and remediation
// deployment 3 ship nothing.
func summaries() []dora.DeploymentSummary {
	d3 := deployment(3, "2026-03-04T10:00:00Z")
	d3.Remediation = true
	causedBy1 := func(id int64) dora.Incident {
		i := incident(1, "2026-03-02T11:00:00Z", "")
		i.ID = id
		return i
	}
	return dora.SummariseDeployments(
		[]dora.Deployment{deployment(1, "2026-03-02T10:00:00Z"), deployment(2, "2026-03-03T10:00:00Z"), d3},
		[]dora.Change{
			change(1, "2026-03-02T09:00:00Z"),
			change(1, "2026-03-01T22:00:00Z"),
			change(2, "2026-03-01T10:00:00Z"),
		},
		[]dora.Incident{causedBy1(7), causedBy1(8), {
			ID: 9, Service: "", CausedByDeploymentID: nil, Severity: "", Title: "",
			StartedAt: at("2026-03-03T11:00:00Z"), ResolvedAt: nil,
		}})
}

func deploymentIDs(ds []dora.DeploymentSummary) []int64 {
	ids := []int64{}
	for _, d := range ds {
		ids = append(ids, d.ID)
	}
	return ids
}

func TestADeploymentSummaryCountsItsChangesAndNamesTheIncidentsItCaused(t *testing.T) {
	first := summaries()[0]

	if first.Changes != 2 || !first.Failed || !slices.Equal(first.CausedIncidentIDs, []int64{7, 8}) {
		t.Errorf("summary = %+v, want 2 changes, failed, incidents [7 8]", first)
	}
	if second := summaries()[1]; second.Failed || second.CausedIncidentIDs == nil {
		t.Errorf("summary = %+v, want not failed and an empty incident list", second)
	}
}

func TestALongestLeadTimeIsFromTheOldestCommitAndAbsentWithoutChanges(t *testing.T) {
	s := summaries()

	assertFloat(t, "longest lead time", s[0].LongestLeadTimeHours, 12)
	if s[2].LongestLeadTimeHours != nil {
		t.Errorf("longest lead time without changes = %v, want nil", *s[2].LongestLeadTimeHours)
	}
}

func TestDeploymentsAreSelectedByWhetherTheyFailedAndWhetherTheyWereRemediation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		filter dora.DeploymentFilter
		want   []int64
	}{
		{"any outcome and purpose selects every deployment", dora.DeploymentFilter{Outcome: dora.AnyOutcome, Purpose: dora.AnyPurpose}, []int64{1, 2, 3}},
		{"caused an incident selects those that failed", dora.DeploymentFilter{Outcome: dora.CausedIncident, Purpose: dora.AnyPurpose}, []int64{1}},
		{"caused no incident selects the rest", dora.DeploymentFilter{Outcome: dora.CausedNoIncident, Purpose: dora.AnyPurpose}, []int64{2, 3}},
		{"remediation work selects remediation", dora.DeploymentFilter{Outcome: dora.AnyOutcome, Purpose: dora.RemediationWork}, []int64{3}},
		{"planned work selects planned work", dora.DeploymentFilter{Outcome: dora.AnyOutcome, Purpose: dora.PlannedWork}, []int64{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := deploymentIDs(dora.SelectDeployments(summaries(), tc.filter)); !slices.Equal(got, tc.want) {
				t.Errorf("ids = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDeploymentsCanBeSortedNewestFirstOrByLongestLeadTimeWithThoseWithoutChangesLast(t *testing.T) {
	if got := deploymentIDs(dora.SortDeployments(summaries(), dora.DeploymentsNewestFirst)); !slices.Equal(got, []int64{3, 2, 1}) {
		t.Errorf("newest first = %v", got)
	}
	if got := deploymentIDs(dora.SortDeployments(summaries(), dora.LongestLeadTime)); !slices.Equal(got, []int64{2, 1, 3}) {
		t.Errorf("longest lead time = %v", got)
	}
}

func TestADeploymentOrderIsParsedFromItsNameAndAnUnknownNameIsRefused(t *testing.T) {
	if got, err := dora.ParseDeploymentOrder("longest_lead_time"); err != nil {
		t.Errorf("ParseDeploymentOrder(longest_lead_time): %v", err)
	} else if got != dora.LongestLeadTime {
		t.Errorf("ParseDeploymentOrder(longest_lead_time) = %q, want longest_lead_time", got)
	}
	if _, err := dora.ParseDeploymentOrder("random"); err == nil {
		t.Error("ParseDeploymentOrder(random) succeeded, want an error")
	}
}
