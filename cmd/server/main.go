package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/claude-code/observability/internal/agent"
	"github.com/claude-code/observability/internal/cli"
	"github.com/claude-code/observability/internal/config"
	"github.com/claude-code/observability/internal/domain"
	"github.com/claude-code/observability/internal/handler"
	"github.com/claude-code/observability/internal/repository"
	"github.com/claude-code/observability/internal/service"
	"github.com/claude-code/observability/internal/stream"
	"github.com/claude-code/observability/web"
)

// BuildServer constructs and wires the HTTP server instance.
func BuildServer(cfg *config.Config) *http.Server {
	srv, _ := BuildServerWithShutdown(cfg, nil)
	return srv
}

// BuildServerWithShutdown constructs the server with an optional shutdown hook and returns its EventBus.
func BuildServerWithShutdown(cfg *config.Config, onShutdown func()) (*http.Server, *service.EventBus) {
	store, err := repository.OpenStore(cfg.DBPath, cfg.MaxTraces, cfg.MaxSessions, cfg.Capture)
	if err != nil {
		log.Fatalf("open observability database: %v", err)
	}
	scoreStore := repository.NewScoreStore(cfg.MaxTraces)
	saved, _, _ := store.ListTraces(domain.TraceFilter{})
	for i := len(saved) - 1; i >= 0; i-- {
		for _, score := range saved[i].Scores {
			_ = scoreStore.SaveScore(score)
		}
	}

	eventBus := service.NewEventBus()
	traceSvc := service.NewTraceService(store, eventBus)
	if !cfg.Capture {
		traceSvc.MetadataOnly()
	}
	sessSvc := service.NewSessionService(store, store)
	metricSvc := service.NewMetricsService(store, store)
	scoreSvc := service.NewScoreService(scoreStore, store)

	runner := agent.NewRunner(traceSvc, cfg.AnthropicAPIKey, cfg.DefaultModel)

	var release func()
	if os.Getenv("OBS_MANAGED") == "1" {
		release = onShutdown
	}
	router := handler.NewRouter(handler.RouterConfig{
		AI:             handler.NewLocalAI(cfg.LocalModel),
		Leases:         handler.NewLeases(release, 8*time.Second),
		TraceHandler:   handler.NewTraceHandler(traceSvc, store),
		SessionHandler: handler.NewSessionHandler(sessSvc),
		MetricsHandler: handler.NewMetricsHandler(metricSvc),
		ScoreHandler:   handler.NewScoreHandler(scoreSvc),
		ExportHandler:  handler.NewExportHandler(traceSvc),
		IngestHandler:  handler.NewIngestHandler(traceSvc),
		AgentHandler:   handler.NewAgentHandler(runner),
		SSEHandler:     handler.NewSSEHandler(eventBus),
		StaticFS:       web.GetFileSystem(),
		OnShutdown:     onShutdown,
	})

	mux := http.NewServeMux()
	mux.Handle("/", router)
	mux.HandleFunc("GET /api/v1/info", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"app": "agent-observability", "capture": cfg.Capture, "localModel": cfg.LocalModel, "maxSessions": cfg.MaxSessions, "capacity": cfg.MaxTraces})
	})
	srv := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      0, // Streaming SSE / live events require zero write deadline
	}
	srv.RegisterOnShutdown(func() { store.Close() })
	return srv, eventBus
}

func main() {
	cfg := config.Load()

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "antigravity":
			if err := antigravityCommand(os.Args[2:], cfg); err != nil {
				log.Fatal(err)
			}
			return
		case "stream":
			if len(os.Args) != 3 {
				log.Fatal("usage: server stream codex|opencode")
			}
			if err := stream.Pipe(os.Args[2], cfg.Port); err != nil {
				log.Fatal(err)
			}
			return
		case "import":
			if err := stream.Import(os.Stdin, cfg.Port); err != nil {
				log.Fatal(err)
			}
			return
		case "start":
			if err := cli.StartBackground(cfg.Port); err != nil {
				log.Fatalf("Failed to start daemon: %v", err)
			}
			return
		case "stop":
			_ = cli.Stop(cfg.Port)
			return
		case "status":
			_ = cli.PrintStatus(cfg.Port)
			return
		case "open":
			_ = cli.OpenBrowser(fmt.Sprintf("http://localhost:%d", cfg.Port))
			return
		default:
			log.Fatal("usage: server [start|stop|status|open|stream|antigravity|import]")
		}
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	srv, _ := BuildServerWithShutdown(cfg, func() {
		quit <- os.Interrupt
	})

	go func() {
		log.Printf("==========================================================")
		log.Printf(" Agent Observability")
		log.Printf(" Dashboard UI: http://localhost:%d", cfg.Port)
		log.Printf("==========================================================")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server startup failed: %v", err)
		}
	}()

	<-quit

	log.Println("Shutting down server gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	log.Println("Server exited cleanly.")
}
