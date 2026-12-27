package api

import (
	"context"
	"encoding/json"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"io"
	"net/http"
	"strconv"
	"sync"
	"telemetry-final/internal/analytics"
	"time"
)

type response struct {
	result analytics.Result
	err    error
}
type job struct {
	ctx   context.Context
	event analytics.Event
	done  chan response
}
type Server struct {
	store     *Store
	queue     chan job
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	registry  *prometheus.Registry
	requests  *prometheus.CounterVec
	latency   *prometheus.HistogramVec
	anomalies prometheus.Counter
	events    prometheus.Counter
	hits      *prometheus.CounterVec
	depth     prometheus.Gauge
}

func New(store *Store, workers, capacity int) *Server {
	if workers < 1 {
		workers = 1
	}
	if capacity < 1 {
		capacity = 1
	}
	s := &Server{store: store, queue: make(chan job, capacity), registry: prometheus.NewRegistry()}
	s.requests = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "telemetry_http_requests_total", Help: "Completed requests by bounded route and status."}, []string{"route", "status"})
	s.latency = prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "telemetry_http_duration_seconds", Help: "HTTP latency", Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2, 5}}, []string{"route"})
	s.anomalies = prometheus.NewCounter(prometheus.CounterOpts{Name: "telemetry_anomalies_total", Help: "Events anomalous in CPU or RPS after warmup."})
	s.events = prometheus.NewCounter(prometheus.CounterOpts{Name: "telemetry_events_total", Help: "Events successfully analyzed."})
	s.hits = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "telemetry_cache_reads_total", Help: "Analysis cache outcomes."}, []string{"outcome"})
	s.depth = prometheus.NewGauge(prometheus.GaugeOpts{Name: "telemetry_queue_depth", Help: "Events pending processing."})
	s.registry.MustRegister(s.requests, s.latency, s.anomalies, s.events, s.hits, s.depth, prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	for i := 0; i < workers; i++ {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case j := <-s.queue:
					s.depth.Dec()
					if j.ctx.Err() != nil {
						j.done <- response{err: j.ctx.Err()}
						continue
					}
					out, err := s.store.Append(j.ctx, j.event)
					if err == nil {
						s.events.Inc()
						if out.Anomaly {
							s.anomalies.Inc()
						}
					}
					j.done <- response{out, err}
				}
			}
		}()
	}
	return s
}

// Close follows HTTP shutdown; jobs do not outlive the configured HTTP deadline.
func (s *Server) Close() { s.cancel(); s.wg.Wait() }

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
		w.ResponseWriter.WriteHeader(code)
	}
}
func (w *statusWriter) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}
func (s *Server) measure(route string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		defer func() {
			if recover() != nil {
				if sw.code == 0 {
					reply(sw, 500, map[string]string{"error": "internal server error"})
				} else {
					panic(http.ErrAbortHandler)
				}
			}
			code := sw.code
			if code == 0 {
				code = 200
			}
			s.requests.WithLabelValues(route, strconv.Itoa(code)).Inc()
			s.latency.WithLabelValues(route).Observe(time.Since(start).Seconds())
		}()
		h(sw, r)
	}
}
func reply(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /ingest", s.measure("/ingest", s.ingest))
	m.HandleFunc("GET /analyze", s.measure("/analyze", s.analyze))
	m.Handle("GET /metrics", promhttp.HandlerFor(s.registry, promhttp.HandlerOpts{}))
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, c := context.WithTimeout(r.Context(), time.Second)
		defer c()
		if s.store.Client.Ping(ctx).Err() != nil {
			reply(w, 503, map[string]string{"error": "redis unavailable"})
			return
		}
		reply(w, 200, map[string]string{"status": "ready"})
	})
	return m
}
func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()
	var e analytics.Event
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&e); err != nil {
		reply(w, 400, map[string]string{"error": "invalid JSON"})
		return
	}
	var extra interface{}
	if d.Decode(&extra) != io.EOF {
		reply(w, 400, map[string]string{"error": "one JSON object required"})
		return
	}
	if err := e.Validate(); err != nil {
		reply(w, 400, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	j := job{ctx: ctx, event: e, done: make(chan response, 1)}
	s.depth.Inc()
	select {
	case s.queue <- j:
	default:
		s.depth.Dec()
		reply(w, 503, map[string]string{"error": "queue full"})
		return
	}
	select {
	case out := <-j.done:
		if out.err != nil {
			reply(w, 503, map[string]string{"error": "storage or processing unavailable; event may already be committed"})
			return
		}
		reply(w, 201, out.result)
	case <-ctx.Done():
		reply(w, 504, map[string]string{"error": "deadline exceeded; event may already be committed"})
	}
}
func (s *Server) analyze(w http.ResponseWriter, r *http.Request) {
	ctx, c := context.WithTimeout(r.Context(), 2*time.Second)
	defer c()
	cache := r.URL.Query().Get("cache") != "false"
	out, hit, err := s.store.Analyze(ctx, cache)
	if err != nil {
		reply(w, 503, map[string]string{"error": "redis unavailable"})
		return
	}
	label := "miss"
	if !cache {
		label = "bypass"
	} else if hit {
		label = "hit"
	}
	s.hits.WithLabelValues(label).Inc()
	w.Header().Set("X-Cache", label)
	reply(w, 200, out)
}
