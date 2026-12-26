package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"

	"21-king/internal/api"
	"21-king/internal/store"
)

//go:embed internal/store/migrations/*.sql
var migrationsFS embed.FS

//go:embed web
var webFS embed.FS

//go:embed data/strategy/*.json
var strategyFS embed.FS

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	charts := loadEmbeddedCharts()

	var st *store.Store
	if os.Getenv("SKIP_DB") != "1" {
		var err error
		st, err = store.Connect(ctx)
		if err != nil {
			log.Printf("postgres unavailable (%v); using in-memory rules", err)
			st = nil
		} else {
			defer st.Close()
			if err := runMigrations(ctx, st); err != nil {
				log.Fatalf("migrate: %v", err)
			}
			if err := syncChartsToDB(ctx, st, charts); err != nil {
				log.Printf("strategy chart sync: %v", err)
			}
			log.Println("postgres connected and migrated")
		}
	}

	srvAPI := api.New(st)
	srvAPI.SetCharts(charts)
	if st != nil {
		srvAPI.Jobs.OnComplete = func(name, chartPath string) {
			raw, err := os.ReadFile(chartPath)
			if err != nil {
				log.Printf("read completed chart: %v", err)
				return
			}
			var meta struct {
				HouseEdge  float64 `json:"house_edge"`
				PlayerEdge float64 `json:"player_edge"`
			}
			if err := json.Unmarshal(raw, &meta); err != nil {
				log.Printf("parse completed chart: %v", err)
				return
			}
			if err := st.UpsertStrategyChart(context.Background(), name, meta.HouseEdge, meta.PlayerEdge, raw); err != nil {
				log.Printf("persist completed chart: %v", err)
			}
			charts[name] = json.RawMessage(raw)
		}
	}
	mux := http.NewServeMux()
	srvAPI.Routes(mux)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("web fs: %v", err)
	}
	mux.Handle("/", http.FileServer(http.FS(static)))

	addr := envOr("ADDR", ":8080")
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           withCORS(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("21-king listening on %s", addr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
}

func runMigrations(ctx context.Context, st *store.Store) error {
	entries, err := fs.ReadDir(migrationsFS, "internal/store/migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	// ReadDir order is lexical — 001, 002, …
	for _, name := range names {
		sqlBytes, err := migrationsFS.ReadFile(path.Join("internal/store/migrations", name))
		if err != nil {
			return err
		}
		if err := st.Migrate(ctx, string(sqlBytes)); err != nil {
			return err
		}
		log.Printf("applied %s", name)
	}
	return nil
}

func loadEmbeddedCharts() map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	entries, err := fs.ReadDir(strategyFS, "data/strategy")
	if err != nil {
		log.Printf("no embedded strategy charts: %v", err)
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := strategyFS.ReadFile(path.Join("data/strategy", e.Name()))
		if err != nil {
			log.Printf("read chart %s: %v", e.Name(), err)
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".json")
		out[name] = json.RawMessage(raw)
		log.Printf("loaded strategy chart %s", name)
	}
	return out
}

func syncChartsToDB(ctx context.Context, st *store.Store, charts map[string]json.RawMessage) error {
	for name, raw := range charts {
		var meta struct {
			HouseEdge  float64 `json:"house_edge"`
			PlayerEdge float64 `json:"player_edge"`
		}
		if err := json.Unmarshal(raw, &meta); err != nil {
			return err
		}
		if err := st.UpsertStrategyChart(ctx, name, meta.HouseEdge, meta.PlayerEdge, raw); err != nil {
			return err
		}
	}
	return nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, PUT, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
