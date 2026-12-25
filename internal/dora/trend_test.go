package dora_test

import (
	"testing"
	"time"

	"github.com/ianflanagan1/dora-mcp/internal/dora"
)

func assertBuckets(t *testing.T, got []dora.Bucket, want []dora.Bucket) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d buckets, want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if !g.From.Equal(w.From) || !g.To.Equal(w.To) || g.Extent != w.Extent {
			t.Errorf("bucket %d = %s to %s extent %s, want %s to %s extent %s",
				i, g.From.Format(time.RFC3339), g.To.Format(time.RFC3339), g.Extent,
				w.From.Format(time.RFC3339), w.To.Format(time.RFC3339), w.Extent)
		}
	}
}

func window(from string, to string) dora.Window {
	return dora.Window{From: at(from), To: at(to)}
}

func TestWeeksStartOnMondayAndABucketCutShortByThePeriodIsMarkedPartial(t *testing.T) {
	// From a Wednesday to the end of a Thursday.
	buckets := dora.Buckets(window("2026-03-04T00:00:00Z", "2026-03-20T00:00:00Z"), dora.Weekly)

	assertBuckets(t, buckets, []dora.Bucket{
		{Window: window("2026-03-04T00:00:00Z", "2026-03-09T00:00:00Z"), Extent: dora.PartOfPeriod},
		{Window: window("2026-03-09T00:00:00Z", "2026-03-16T00:00:00Z"), Extent: dora.WholePeriod},
		{Window: window("2026-03-16T00:00:00Z", "2026-03-20T00:00:00Z"), Extent: dora.PartOfPeriod},
	})
}

func TestMonthsFollowTheCalendar(t *testing.T) {
	buckets := dora.Buckets(window("2026-01-01T00:00:00Z", "2026-04-01T00:00:00Z"), dora.Monthly)

	assertBuckets(t, buckets, []dora.Bucket{
		{Window: window("2026-01-01T00:00:00Z", "2026-02-01T00:00:00Z"), Extent: dora.WholePeriod},
		{Window: window("2026-02-01T00:00:00Z", "2026-03-01T00:00:00Z"), Extent: dora.WholePeriod},
		{Window: window("2026-03-01T00:00:00Z", "2026-04-01T00:00:00Z"), Extent: dora.WholePeriod},
	})
}

func TestQuartersFollowTheCalendar(t *testing.T) {
	buckets := dora.Buckets(window("2026-02-15T00:00:00Z", "2026-10-01T00:00:00Z"), dora.Quarterly)

	assertBuckets(t, buckets, []dora.Bucket{
		{Window: window("2026-02-15T00:00:00Z", "2026-04-01T00:00:00Z"), Extent: dora.PartOfPeriod},
		{Window: window("2026-04-01T00:00:00Z", "2026-07-01T00:00:00Z"), Extent: dora.WholePeriod},
		{Window: window("2026-07-01T00:00:00Z", "2026-10-01T00:00:00Z"), Extent: dora.WholePeriod},
	})
}

func TestEachPointOfATrendCoversOnlyTheDeploymentsInItsBucket(t *testing.T) {
	trend := dora.CalculateTrend(window("2026-03-02T00:00:00Z", "2026-03-16T00:00:00Z"), dora.Weekly,
		[]dora.Deployment{
			deployment(1, "2026-03-03T10:00:00Z"),
			deployment(2, "2026-03-04T10:00:00Z"),
			deployment(3, "2026-03-10T10:00:00Z"),
		}, nil, []dora.Incident{incident(3, "2026-03-10T11:00:00Z", "")})

	if len(trend) != 2 {
		t.Fatalf("got %d points, want 2", len(trend))
	}
	if trend[0].Deployments != 2 || trend[1].Deployments != 1 {
		t.Errorf("deployments = %d and %d, want 2 and 1", trend[0].Deployments, trend[1].Deployments)
	}
	assertFloat(t, "first week change failure rate", trend[0].ChangeFailureRate, 0)
	assertFloat(t, "second week change failure rate", trend[1].ChangeFailureRate, 1)
}

func TestAnIntervalIsParsedFromItsNameAndAnUnknownNameIsRefused(t *testing.T) {
	if got, err := dora.ParseInterval("quarter"); err != nil {
		t.Errorf("ParseInterval(quarter): %v", err)
	} else if got != dora.Quarterly {
		t.Errorf("ParseInterval(quarter) = %q, want quarter", got)
	}
	if _, err := dora.ParseInterval("fortnight"); err == nil {
		t.Error("ParseInterval(fortnight) succeeded, want an error")
	}
}
