package api

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/redis/go-redis/v9"
	"strconv"
	"telemetry-final/internal/analytics"
	"time"
)

// One atomic Redis transaction defines the shared arrival order across all pods.
// A Redis list stores only 51 events: current plus the preceding window.
var appendScript = redis.NewScript(`
local seq=redis.call('INCR',KEYS[1])
redis.call('RPUSH',KEYS[2],ARGV[1])
redis.call('LTRIM',KEYS[2],-51,-1)
return {seq,redis.call('LRANGE',KEYS[2],0,-1)}
`)
var readScript = redis.NewScript(`
return {redis.call('GET',KEYS[1]) or '0',redis.call('LRANGE',KEYS[2],0,-1)}
`)

type Store struct{ Client *redis.Client }

func (s *Store) snapshot(ctx context.Context, event *analytics.Event) (int64, []analytics.Event, error) {
	keys := []string{"telemetry:{demo}:seq", "telemetry:{demo}:window"}
	var raw interface{}
	var err error
	if event != nil {
		b, _ := json.Marshal(event)
		raw, err = appendScript.Run(ctx, s.Client, keys, string(b)).Result()
	} else {
		raw, err = readScript.Run(ctx, s.Client, keys).Result()
	}
	if err != nil {
		return 0, nil, err
	}
	parts, ok := raw.([]interface{})
	if !ok || len(parts) != 2 {
		return 0, nil, fmt.Errorf("invalid snapshot response")
	}
	seq, err := strconv.ParseInt(fmt.Sprint(parts[0]), 10, 64)
	if err != nil {
		return 0, nil, err
	}
	rows, ok := parts[1].([]interface{})
	if !ok {
		return 0, nil, fmt.Errorf("invalid history response")
	}
	events := make([]analytics.Event, len(rows))
	for i, row := range rows {
		if err = json.Unmarshal([]byte(fmt.Sprint(row)), &events[i]); err != nil {
			return 0, nil, err
		}
	}
	return seq, events, nil
}
func (s *Store) Append(ctx context.Context, e analytics.Event) (analytics.Result, error) {
	seq, events, err := s.snapshot(ctx, &e)
	if err != nil {
		return analytics.Result{}, err
	}
	return analytics.Analyze(events[:len(events)-1], e, seq), nil
}

// cachedSnapshot atomically checks the cache for the same Redis arrival sequence.
// A cache hit skips transferring and decoding the 51-event history.
var cachedSnapshot = redis.NewScript(`
local seq=redis.call('GET',KEYS[1]) or '0'
if ARGV[1]=='true' then
 local cached=redis.call('GET',KEYS[3]..seq)
 if cached then return {seq,cached,{}} end
end
return {seq,'',redis.call('LRANGE',KEYS[2],0,-1)}
`)

func (s *Store) Analyze(ctx context.Context, cache bool) (analytics.Result, bool, error) {
	const prefix = "telemetry:{demo}:analysis:"
	raw, err := cachedSnapshot.Run(ctx, s.Client, []string{"telemetry:{demo}:seq", "telemetry:{demo}:window", prefix}, strconv.FormatBool(cache)).Result()
	if err != nil {
		return analytics.Result{}, false, err
	}
	parts, ok := raw.([]interface{})
	if !ok || len(parts) != 3 {
		return analytics.Result{}, false, fmt.Errorf("invalid snapshot response")
	}
	seq, err := strconv.ParseInt(fmt.Sprint(parts[0]), 10, 64)
	if err != nil {
		return analytics.Result{}, false, err
	}
	if data := fmt.Sprint(parts[1]); data != "" {
		var result analytics.Result
		if err = json.Unmarshal([]byte(data), &result); err != nil {
			return result, false, err
		}
		return result, true, nil
	}
	rows, ok := parts[2].([]interface{})
	if !ok {
		return analytics.Result{}, false, fmt.Errorf("invalid history")
	}
	if len(rows) == 0 {
		return analytics.Result{}, false, nil
	}
	events := make([]analytics.Event, len(rows))
	for i, row := range rows {
		if err = json.Unmarshal([]byte(fmt.Sprint(row)), &events[i]); err != nil {
			return analytics.Result{}, false, err
		}
	}
	result := analytics.Analyze(events[:len(events)-1], events[len(events)-1], seq)
	if cache {
		data, _ := json.Marshal(result)
		_ = s.Client.Set(ctx, fmt.Sprintf("%s%d", prefix, seq), data, 5*time.Second).Err()
	}
	return result, false, nil
}
