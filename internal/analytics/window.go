// Package analytics implements a one-step mean forecast and causal anomaly detection.
package analytics

import (
	"errors"
	"math"
	"time"
)

const WindowSize = 50
const Threshold = 2.0

type Event struct {
	Timestamp time.Time `json:"timestamp"`
	CPU       float64   `json:"cpu"`
	RPS       float64   `json:"rps"`
}

func (e Event) Validate() error {
	if e.Timestamp.IsZero() {
		return errors.New("timestamp is required (RFC3339)")
	}
	if math.IsNaN(e.CPU) || math.IsInf(e.CPU, 0) || e.CPU < 0 || e.CPU > 100 {
		return errors.New("cpu must be finite and between 0 and 100")
	}
	if math.IsNaN(e.RPS) || math.IsInf(e.RPS, 0) || e.RPS < 0 || e.RPS > 1e9 {
		return errors.New("rps must be finite and between 0 and 1e9")
	}
	return nil
}

type Signal struct {
	Mean         float64 `json:"mean"`
	StdDev       float64 `json:"stddev"`
	ZScore       float64 `json:"z_score"`
	Anomaly      bool    `json:"anomaly"`
	ZeroVariance bool    `json:"zero_variance"`
}

type Result struct {
	Sequence    int64     `json:"sequence"`
	SampleCount int       `json:"sample_count"`
	Ready       bool      `json:"ready"`
	Timestamp   time.Time `json:"timestamp"`
	CPU         Signal    `json:"cpu"`
	RPS         Signal    `json:"rps"`
	Anomaly     bool      `json:"anomaly"`
}

// signal uses population variance of the preceding window, excluding the event.
// A changed constant signal is an anomaly; z_score stays finite in JSON.
func signal(history []float64, current float64) Signal {
	s := Signal{}
	for i, v := range history {
		delta := v - s.Mean
		s.Mean += delta / float64(i+1)
		s.StdDev += delta * (v - s.Mean)
	}
	if len(history) == 0 {
		return s
	}
	s.StdDev = math.Sqrt(math.Max(s.StdDev/float64(len(history)), 0))
	if s.StdDev < 1e-9 {
		s.ZeroVariance = true
		s.Anomaly = math.Abs(current-s.Mean) > 1e-9
	} else {
		s.ZScore = (current - s.Mean) / s.StdDev
		s.Anomaly = math.Abs(s.ZScore) > Threshold
	}
	return s
}

// Analyze forecasts the current event with the previous 50 events.
// Startup events are marked not ready and are not classified as anomalies.
// Ordering is Redis arrival sequence, not client timestamp order.
func Analyze(history []Event, current Event, sequence int64) Result {
	if len(history) > WindowSize {
		history = history[len(history)-WindowSize:]
	}
	cpu, rps := make([]float64, len(history)), make([]float64, len(history))
	for i, e := range history {
		cpu[i] = e.CPU
		rps[i] = e.RPS
	}
	out := Result{Sequence: sequence, SampleCount: len(history), Ready: len(history) == WindowSize, Timestamp: current.Timestamp, CPU: signal(cpu, current.CPU), RPS: signal(rps, current.RPS)}
	if !out.Ready {
		out.CPU.Anomaly = false
		out.RPS.Anomaly = false
	}
	out.Anomaly = out.CPU.Anomaly || out.RPS.Anomaly
	return out
}
