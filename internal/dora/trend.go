package dora

import (
	"fmt"
	"time"
)

// Interval is the length of the buckets a trend is split into.
type Interval string

// The intervals a trend can be split into. Each is a calendar period in UTC;
// weeks start on Monday.
const (
	Weekly    Interval = "week"
	Monthly   Interval = "month"
	Quarterly Interval = "quarter"
)

// ParseInterval parses the name of an interval.
func ParseInterval(s string) (Interval, error) {
	switch s {
	case string(Weekly), string(Monthly), string(Quarterly):
		return Interval(s), nil
	default:
		return "", fmt.Errorf("must be %s, %s or %s, got %q", Weekly, Monthly, Quarterly, s)
	}
}

// Extent is how much of its calendar period a bucket covers.
type Extent string

// The extents a bucket can have. A bucket that the window cuts short covers
// part of its period.
const (
	WholePeriod  Extent = "whole"
	PartOfPeriod Extent = "part"
)

// Bucket is one interval of a trend, and how much of its calendar period the
// window lets it cover.
type Bucket struct {
	Window
	Extent Extent
}

// TrendPoint is the metrics of one bucket of a trend.
type TrendPoint struct {
	Bucket
	Metrics
}

// Buckets splits the window into calendar intervals. The first and last
// buckets are clipped to the window.
func Buckets(w Window, iv Interval) []Bucket {
	var buckets []Bucket
	for start := iv.start(w.From); start.Before(w.To); {
		end := iv.next(start)
		b := Bucket{
			Window: Window{From: latest(start, w.From), To: earliest(end, w.To)},
			Extent: extent(Window{From: start, To: end}, w),
		}
		buckets = append(buckets, b)
		start = end
	}
	return buckets
}

// extent returns how much of the calendar period the window lets a bucket
// cover.
func extent(period Window, w Window) Extent {
	if period.From.Before(w.From) || period.To.After(w.To) {
		return PartOfPeriod
	}
	return WholePeriod
}

func latest(a time.Time, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earliest(a time.Time, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// CalculateTrend returns the metrics of each bucket the window splits into,
// for the deployments made in that bucket.
func CalculateTrend(w Window, iv Interval, deployments []Deployment, changes []Change, incidents []Incident) []TrendPoint {
	var trend []TrendPoint
	for _, b := range Buckets(w, iv) {
		trend = append(trend, TrendPoint{Bucket: b, Metrics: Calculate(b.Window, deployments, changes, incidents)})
	}
	return trend
}

// start returns the start of the calendar interval that t falls in.
func (iv Interval) start(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	switch iv {
	case Weekly:
		day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		return day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	case Monthly:
		return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	case Quarterly:
		return time.Date(y, (m-1)/3*3+1, 1, 0, 0, 0, 0, time.UTC)
	}
	panic(fmt.Sprintf("unknown interval %q", iv))
}

// next returns the start of the interval after the one starting at start.
func (iv Interval) next(start time.Time) time.Time {
	switch iv {
	case Weekly:
		return start.AddDate(0, 0, 7)
	case Monthly:
		return start.AddDate(0, 1, 0)
	case Quarterly:
		return start.AddDate(0, 3, 0)
	}
	panic(fmt.Sprintf("unknown interval %q", iv))
}
