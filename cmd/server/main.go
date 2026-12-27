package main

import (
	"context"
	"errors"
	"github.com/redis/go-redis/v9"
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"telemetry-final/internal/api"
	"time"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func number(k string, d int) int {
	v, err := strconv.Atoi(env(k, strconv.Itoa(d)))
	if err != nil || v < 1 || v > 65536 {
		log.Fatalf("invalid %s", k)
	}
	return v
}
func main() {
	client := redis.NewClient(&redis.Options{Addr: env("REDIS_ADDR", "localhost:6379"), Password: os.Getenv("REDIS_PASSWORD"), PoolSize: 32, DialTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second, MaxRetries: -1, ContextTimeoutEnabled: true})
	defer client.Close()
	service := api.New(&api.Store{Client: client}, number("WORKERS", 8), number("QUEUE_SIZE", 1024))
	defer service.Close()
	server := &http.Server{Addr: env("HTTP_ADDR", ":8080"), Handler: service.Handler(), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	// pprof is disabled unless explicitly enabled; never exposed through public Service/Ingress.
	var debug *http.Server
	if addr := os.Getenv("PPROF_ADDR"); addr != "" {
		debug = &http.Server{Addr: addr, Handler: http.DefaultServeMux, ReadHeaderTimeout: 3 * time.Second}
		go func() {
			if err := debug.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Print(err)
			}
		}()
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	errorsCh := make(chan error, 1)
	go func() { errorsCh <- server.ListenAndServe() }()
	log.Printf("telemetry listening on %s", server.Addr)
	select {
	case <-ctx.Done():
	case err := <-errorsCh:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP failed: %v", err)
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		_ = server.Close()
	}
	if debug != nil {
		_ = debug.Shutdown(shutdown)
	}
}
