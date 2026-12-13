package deliveryprofile_test

import (
	"math"
	"strings"
	"testing"

	"github.com/ianflanagan1/dora-mcp/internal/deliveryprofile"
)

func TestAProfileWithEveryMeasureInRangeIsParsed(t *testing.T) {
	p, err := deliveryprofile.ParseProfile("api", "Core", 1.5, 12, 0.1, 2)
	if err != nil {
		t.Fatal(err)
	}

	if p.Name != "api" || p.Team != "Core" || p.DeploysPerWeekday != 1.5 || p.LeadTimeHours != 12 ||
		p.FailureChance != 0.1 || p.RecoveryHours != 2 {
		t.Errorf("profile = %+v", p)
	}
}

func TestAProfileWithAMeasureOutOfRangeIsRefusedNamingTheMeasure(t *testing.T) {
	for _, tc := range []struct {
		name                                       string
		service, team                              string
		deploys, leadTime, failureChance, recovery float64
		want                                       string
	}{
		{"an empty name", "", "Core", 1, 1, 0.1, 1, "name"},
		{"an empty team", "api", "", 1, 1, 0.1, 1, "team"},
		{"no deployments", "api", "Core", 0, 1, 0.1, 1, "deployments per weekday"},
		{"a lead time that is not a number", "api", "Core", 1, math.NaN(), 0.1, 1, "lead time"},
		{"a failure chance above 1", "api", "Core", 1, 1, 1.5, 1, "failure chance"},
		{"an infinite recovery time", "api", "Core", 1, 1, 0.1, math.Inf(1), "recovery time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := deliveryprofile.ParseProfile(tc.service, tc.team, tc.deploys, tc.leadTime, tc.failureChance, tc.recovery)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want one about the %s", err, tc.want)
			}
		})
	}
}
