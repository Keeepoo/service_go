package analytics

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
)

// Metrics are on the held-out stream, after 50 warmup events.
// Accuracy means |prediction-target|/target <= 10% on non-anomalous events.
func TestSyntheticQuality(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	history := make([]Event, 0, 50)
	normal, accurate, fp, anomalies, tp := 0, 0, 0, 0, 0
	for i := 0; i < 10050; i++ {
		label := i >= 50 && i%100 == 0
		e := Event{CPU: 40 + 2*rng.NormFloat64(), RPS: 500 + 10*rng.NormFloat64()}
		if label {
			e.RPS = 900
		}
		out := Analyze(history, e, int64(i+1))
		if out.Ready {
			if label {
				anomalies++
				if out.Anomaly {
					tp++
				}
			} else {
				normal++
				if out.Anomaly {
					fp++
				}
				if math.Abs(out.RPS.Mean-e.RPS)/e.RPS <= .1 {
					accurate++
				}
			}
		}
		history = append(history, e)
		if len(history) > 50 {
			history = history[1:]
		}
	}
	accuracy := float64(accurate) / float64(normal)
	fpr := float64(fp) / float64(normal)
	recall := float64(tp) / float64(anomalies)
	fmt.Printf("seed=42 normal=%d anomalies=%d accuracy(10%% tolerance)=%.4f false_positive=%.4f recall=%.4f\n", normal, anomalies, accuracy, fpr, recall)
	if accuracy <= .7 || fpr >= .1 {
		t.Fatalf("quality targets not reached accuracy=%f fpr=%f", accuracy, fpr)
	}
}
