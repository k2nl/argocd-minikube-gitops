// hello-gitops : petite API Go servie par Argo CD.
// Endpoints : /  /healthz  /readyz  /metrics (format Prometheus, sans dépendance externe)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

// Injecté au build : -ldflags "-X main.version=..."
var version = "dev"

type server struct {
	requests atomic.Uint64
	ready    atomic.Bool
	started  time.Time
}

func newServer() *server {
	s := &server{started: time.Now()}
	s.ready.Store(true)
	return s
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleRoot)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !s.ready.Load() {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready"))
	})
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	return mux
}

func (s *server) handleRoot(w http.ResponseWriter, _ *http.Request) {
	s.requests.Add(1)
	host, _ := os.Hostname()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"app":         "hello-gitops",
		"message":     envOr("APP_MESSAGE", "Déployé par Argo CD 🚀"),
		"environment": envOr("APP_ENV", "local"),
		"version":     version,
		"pod":         host,
	})
}

func (s *server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# HELP hello_gitops_requests_total Requêtes servies sur /\n")
	fmt.Fprintf(w, "# TYPE hello_gitops_requests_total counter\n")
	fmt.Fprintf(w, "hello_gitops_requests_total %d\n", s.requests.Load())
	fmt.Fprintf(w, "# HELP hello_gitops_build_info Version de l'application\n")
	fmt.Fprintf(w, "# TYPE hello_gitops_build_info gauge\n")
	fmt.Fprintf(w, "hello_gitops_build_info{version=%q} 1\n", version)
	fmt.Fprintf(w, "# HELP hello_gitops_uptime_seconds Temps depuis le démarrage\n")
	fmt.Fprintf(w, "# TYPE hello_gitops_uptime_seconds gauge\n")
	fmt.Fprintf(w, "hello_gitops_uptime_seconds %.0f\n", time.Since(s.started).Seconds())
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	s := newServer()
	srv := &http.Server{
		Addr:              ":" + envOr("PORT", "8080"),
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("démarrage", "addr", srv.Addr, "version", version)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("serveur", "err", err)
			os.Exit(1)
		}
	}()

	// Arrêt propre : on passe "not ready" pour que le Service retire le pod, puis on draine.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	s.ready.Store(false)
	logger.Info("arrêt demandé, drain des connexions")
	time.Sleep(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
