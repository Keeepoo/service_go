package analytics

import (
	"math"
	"testing"
	"time"
)

func TestCausalWindow(t *testing.T) {
	h := make([]Event, 50)
	for i := range h {
		h[i] = Event{CPU: 40, RPS: 100}
	}
	r := Analyze(h, Event{CPU: 90, RPS: 900}, 51)
	if !r.Ready || !r.Anomaly || r.RPS.Mean != 100 || !r.RPS.ZeroVariance {
		t.Fatalf("unexpected result %+v", r)
	}
	if math.IsInf(r.RPS.ZScore, 0) || math.IsNaN(r.RPS.ZScore) {
		t.Fatal("nonfinite JSON value")
	}
}
func TestWarmup(t *testing.T) {
	r := Analyze([]Event{{RPS: 100}}, Event{RPS: 900}, 2)
	if r.Ready || r.Anomaly {
		t.Fatal(r)
	}
}
func TestLast50(t *testing.T) {
	h := make([]Event, 60)
	for i := range h {
		h[i].RPS = 100
	}
	for i := 0; i < 10; i++ {
		h[i].RPS = 900
	}
	r := Analyze(h, Event{RPS: 100}, 61)
	if r.RPS.Mean != 100 || r.Anomaly {
		t.Fatal(r)
	}
}
func TestValidation(t *testing.T) {
	for _, e := range []Event{{}, {Timestamp: time.Now(), CPU: 101}, {Timestamp: time.Now(), RPS: -1}} {
		if e.Validate() == nil {
			t.Fatal("accepted invalid event")
		}
	}
}
func TestVariance(t *testing.T) {
	h := make([]Event, 50)
	for i := range h {
		h[i].RPS = 98 + float64(i%5)
	}
	r := Analyze(h, Event{RPS: 105}, 51)
	if math.Abs(r.RPS.StdDev-math.Sqrt(2)) > 1e-10 || !r.RPS.Anomaly {
		t.Fatal(r)
	}
}
