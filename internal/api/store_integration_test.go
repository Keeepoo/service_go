package api

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"telemetry-final/internal/analytics"
)

// REDIS_TEST_ADDR must point to a disposable Redis. Only database 15 is used.
func TestRedisConcurrentSnapshotsAndCache(t *testing.T) {
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set REDIS_TEST_ADDR to a disposable Redis; test uses DB 15")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a := redis.NewClient(&redis.Options{Addr: addr, DB: 15, MaxRetries: -1, ContextTimeoutEnabled: true})
	b := redis.NewClient(&redis.Options{Addr: addr, DB: 15, MaxRetries: -1, ContextTimeoutEnabled: true})
	defer a.Close()
	defer b.Close()
	if err := a.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	keys := []string{"telemetry:{demo}:seq", "telemetry:{demo}:window"}
	for i := 1; i <= 101; i++ {
		keys = append(keys, fmt.Sprintf("telemetry:{demo}:analysis:%d", i))
	}
	if err := a.Del(ctx, keys...).Err(); err != nil {
		t.Fatal(err)
	}
	defer a.Del(context.Background(), keys...)
	stores := []*Store{{Client: a}, {Client: b}}
	results := make(chan analytics.Result, 100)
	errors := make(chan error, 100)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := stores[i%2].Append(ctx, analytics.Event{Timestamp: time.Now().UTC(), CPU: 40, RPS: 500})
			if err != nil {
				errors <- err
				return
			}
			results <- r
		}(i)
	}
	wg.Wait()
	close(results)
	close(errors)
	for err := range errors {
		t.Error(err)
	}
	if t.Failed() {
		return
	}
	seen := map[int64]bool{}
	for r := range results {
		if seen[r.Sequence] {
			t.Errorf("duplicate sequence %d", r.Sequence)
		}
		seen[r.Sequence] = true
		want := int(r.Sequence - 1)
		if want > 50 {
			want = 50
		}
		if r.SampleCount != want || r.Ready != (want == 50) || r.Anomaly {
			t.Errorf("inconsistent snapshot: %+v", r)
		}
	}
	if len(seen) != 100 {
		t.Fatalf("received %d unique results", len(seen))
	}
	if n := a.LLen(ctx, "telemetry:{demo}:window").Val(); n != 51 {
		t.Fatalf("history length %d", n)
	}
	first, hit, err := stores[0].Analyze(ctx, true)
	if err != nil || hit {
		t.Fatalf("first read: hit=%v err=%v", hit, err)
	}
	second, hit, err := stores[1].Analyze(ctx, true)
	if err != nil || !hit || !reflect.DeepEqual(first, second) {
		t.Fatalf("cross-replica cache mismatch: %v", err)
	}
	bypass, hit, err := stores[1].Analyze(ctx, false)
	if err != nil || hit || !reflect.DeepEqual(first, bypass) {
		t.Fatalf("bypass mismatch: %v", err)
	}
	spike, err := stores[1].Append(ctx, analytics.Event{Timestamp: time.Now().UTC(), CPU: 40, RPS: 900})
	if err != nil || !spike.Anomaly || spike.RPS.Mean != 500 {
		t.Fatalf("spike: %+v %v", spike, err)
	}
	fresh, hit, err := stores[0].Analyze(ctx, true)
	if err != nil || hit || fresh.Sequence != 101 || !reflect.DeepEqual(spike, fresh) {
		t.Fatalf("stale cache: %+v hit=%v err=%v", fresh, hit, err)
	}
}
