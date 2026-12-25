// Package seed makes up plausible DORA records.
//
// Each service has a delivery profile, so the services differ the way real
// teams do: some ship small changes several times a day and recover quickly,
// others batch work into rare, riskier releases. The same seed always
// produces the same records.
package seed

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"github.com/ianflanagan1/dora-mcp/internal/deliveryprofile"
	"github.com/ianflanagan1/dora-mcp/internal/dora"
)

// profiles returns the delivery profile of each made-up service.
func profiles() ([]deliveryprofile.Profile, error) {
	measures := []struct {
		name, team                                                     string
		deploysPerWeekday, leadTimeHours, failureChance, recoveryHours float64
	}{
		{"payments-api", "Payments", 3.0, 6, 0.04, 0.8},
		{"checkout-web", "Payments", 1.8, 18, 0.08, 1.5},
		{"auth-service", "Platform", 1.2, 12, 0.06, 1},
		{"search-service", "Discovery", 0.8, 40, 0.12, 4},
		{"recommendations", "Discovery", 0.35, 90, 0.18, 10},
		{"billing-batch", "Finance", 0.12, 240, 0.3, 30},
	}
	ps := make([]deliveryprofile.Profile, 0, len(measures))
	for _, m := range measures {
		p, err := deliveryprofile.ParseProfile(m.name, m.team, m.deploysPerWeekday, m.leadTimeHours, m.failureChance, m.recoveryHours)
		if err != nil {
			return nil, err
		}
		ps = append(ps, p)
	}
	return ps, nil
}

// incidentTitles are the titles a made-up incident may have.
func incidentTitles() []string {
	return []string{
		"Elevated 5xx error rate",
		"Latency above SLO",
		"Failed requests after release",
		"Data not updating",
		"Login failures for some users",
		"Background jobs stuck",
	}
}

// Generate returns made-up records of deployments, changes and incidents in
// the window.
func Generate(seed uint64, w dora.Window) (dora.Records, error) {
	ps, err := profiles()
	if err != nil {
		return dora.Records{}, err
	}
	g := &generator{
		rng: rand.New(rand.NewPCG(seed, seed)), //nolint:gosec // fake data, not security
		end: w.To,
		records: dora.Records{
			Services:    []dora.Service{},
			Deployments: []dora.Deployment{},
			Changes:     []dora.Change{},
			Incidents:   []dora.Incident{},
		},
	}
	for _, p := range ps {
		g.records.Services = append(g.records.Services, dora.Service{Name: p.Name, Team: p.Team})
		g.service(p, w)
	}
	return g.records, nil
}

type generator struct {
	rng     *rand.Rand
	end     time.Time
	records dora.Records
}

func (g *generator) service(p deliveryprofile.Profile, w dora.Window) {
	for day := w.From; day.Before(w.To); day = day.AddDate(0, 0, 1) {
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			continue
		}
		for range g.poisson(p.DeploysPerWeekday) {
			g.deployment(p, day.Add(g.between(9*time.Hour, 18*time.Hour)), plannedWork)
		}
		// Roughly one incident a quarter that no deployment caused.
		if g.rng.Float64() < 1.0/65 {
			g.incident(p, nil, day.Add(g.between(0, 24*time.Hour)))
		}
	}
}

// work is why the generator makes a deployment.
type work int

// The reasons the generator makes a deployment: planned work, or a fix for
// an incident.
const (
	plannedWork work = iota
	remediationWork
)

func (g *generator) deployment(p deliveryprofile.Profile, deployedAt time.Time, why work) {
	if !deployedAt.Before(g.end) {
		return
	}
	id := int64(len(g.records.Deployments) + 1)
	g.records.Deployments = append(g.records.Deployments, dora.Deployment{
		ID: id, Service: p.Name, DeployedAt: deployedAt, Remediation: why == remediationWork,
	})

	changes, leadTime := 1+g.rng.IntN(5), p.LeadTimeHours
	if why == remediationWork {
		changes, leadTime = 1, p.RecoveryHours/2
	}
	for range changes {
		g.records.Changes = append(g.records.Changes, dora.Change{
			ID:           int64(len(g.records.Changes) + 1),
			DeploymentID: id,
			SHA:          fmt.Sprintf("%040x", g.rng.Uint64()),
			CommittedAt:  deployedAt.Add(-g.logNormal(leadTime, 0.8)),
		})
	}

	if why == plannedWork && g.rng.Float64() < p.FailureChance {
		g.incident(p, &id, deployedAt.Add(g.between(5*time.Minute, 6*time.Hour)))
	}
}

func (g *generator) incident(p deliveryprofile.Profile, causedBy *int64, startedAt time.Time) {
	if !startedAt.Before(g.end) {
		return
	}
	titles := incidentTitles()
	recovery := g.logNormal(p.RecoveryHours, 0.9)
	var resolvedAt *time.Time
	if end := startedAt.Add(recovery); end.Before(g.end) {
		resolvedAt = &end
	}
	g.records.Incidents = append(g.records.Incidents, dora.Incident{
		ID:                   int64(len(g.records.Incidents) + 1),
		Service:              p.Name,
		CausedByDeploymentID: causedBy,
		Severity:             []string{"sev1", "sev2", "sev2", "sev3", "sev3", "sev3"}[g.rng.IntN(6)],
		Title:                titles[g.rng.IntN(len(titles))],
		StartedAt:            startedAt,
		ResolvedAt:           resolvedAt,
	})

	// Most failed deployments are fixed forward with a remediation deployment;
	// the rest are rolled back, which ships nothing new.
	if causedBy != nil && g.rng.Float64() < 0.6 {
		g.deployment(p, startedAt.Add(recovery*3/4), remediationWork)
	}
}

// poisson returns a Poisson-distributed count with the given mean.
func (g *generator) poisson(mean float64) int {
	limit, product, n := math.Exp(-mean), g.rng.Float64(), 0
	for product > limit {
		product *= g.rng.Float64()
		n++
	}
	return n
}

// logNormal returns a right-skewed duration with the given median in hours,
// the usual shape of lead and recovery times.
func (g *generator) logNormal(medianHours float64, spread float64) time.Duration {
	hours := math.Exp(math.Log(medianHours) + spread*g.rng.NormFloat64())
	return time.Duration(hours * float64(time.Hour)).Truncate(time.Second)
}

func (g *generator) between(lo time.Duration, hi time.Duration) time.Duration {
	return (lo + time.Duration(g.rng.Int64N(int64(hi-lo)))).Truncate(time.Second)
}
