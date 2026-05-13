// cmd/doctord/main.go
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Sikyy/Internet-doctor-Agent/internal/ai"
	"github.com/Sikyy/Internet-doctor-Agent/internal/ai/llm"
	"github.com/Sikyy/Internet-doctor-Agent/internal/alerting"
	"github.com/Sikyy/Internet-doctor-Agent/internal/config"
	"github.com/Sikyy/Internet-doctor-Agent/internal/eventbus"
	"github.com/Sikyy/Internet-doctor-Agent/internal/plugin"
	"github.com/Sikyy/Internet-doctor-Agent/internal/router"
	"github.com/Sikyy/Internet-doctor-Agent/internal/scheduler"
	"github.com/Sikyy/Internet-doctor-Agent/internal/server"
	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	dataDir, _ := os.UserConfigDir()
	appDir := filepath.Join(dataDir, "internet-doctor")
	os.MkdirAll(appDir, 0755)

	cfgPath := filepath.Join(appDir, "config.yaml")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	db, err := storage.NewDB(filepath.Join(appDir, "doctor.db"))
	if err != nil {
		logger.Error("failed to open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	bus := eventbus.New()
	sched := scheduler.New()

	pluginMgr := plugin.NewManager(cfg.Plugins.Dir, cfg.Plugins.MaxRestarts, logger)

	var provider llm.Provider
	switch cfg.AI.Provider {
	case "claude":
		apiKey, _ := config.GetAPIKey("claude")
		provider = llm.NewClaude(apiKey, cfg.AI.Model)
	case "openai":
		apiKey, _ := config.GetAPIKey("openai")
		provider = llm.NewOpenAI(apiKey, cfg.AI.Model)
	case "custom":
		apiKey, _ := config.GetAPIKey("custom")
		if cfg.AI.CustomFormat == "claude" {
			provider = llm.NewClaudeWithBase(apiKey, cfg.AI.Model, cfg.AI.CustomBaseURL)
		} else {
			provider = llm.NewOpenAIWithBase(apiKey, cfg.AI.Model, cfg.AI.CustomBaseURL)
		}
	default:
		provider = llm.NewOllama(cfg.AI.OllamaURL, cfg.AI.Model)
	}

	contextBuilder := ai.NewContextBuilder(db)
	toolRegistry := ai.NewToolRegistry(pluginMgr.Registry())
	orchestrator := ai.NewOrchestrator(provider, contextBuilder, toolRegistry, bus, db, cfg.AI.MaxReActRounds, logger)

	srv := server.NewServer(db, cfg, cfgPath, orchestrator, pluginMgr, bus, logger, cfg.Server.Port)
	contextBuilder.SetNetworkProvider(srv)

	if cfg.Router.GatewayIP != "" && cfg.Router.Brand != "" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			for _, a := range router.AllAdapters() {
				if a.Name() == cfg.Router.Brand {
					pass, _ := config.GetAPIKey("router")
					if err := a.Login(ctx, router.Credentials{
						IP: cfg.Router.GatewayIP, Username: cfg.Router.Username, Password: pass,
					}); err == nil {
						srv.SetRouterAdapter(a)
						logger.Info("router connected", "brand", cfg.Router.Brand, "ip", cfg.Router.GatewayIP)
					} else {
						logger.Warn("router login failed", "error", err)
					}
					break
				}
			}
		}()
	}

	bus.Subscribe("*", func(e eventbus.Event) {
		srv.WSHub().Broadcast(e)
	})

	alertEval := alerting.New(db, bus, srv.WSHub().Broadcast, logger)
	alertEval.SetDiagnoseFunc(func(ctx context.Context, trigger string) {
		result, err := orchestrator.Diagnose(ctx, trigger)
		if err != nil {
			logger.Error("auto-diagnosis failed", "error", err)
			return
		}
		logger.Info("auto-diagnosis completed",
			"confidence", result.Confidence,
			"root_cause", result.RootCause,
		)
	})
	alertEval.Start()

	manifests, err := pluginMgr.Discover()
	if err != nil {
		logger.Warn("plugin discovery failed", "error", err)
	}
	for _, m := range manifests {
		if err := pluginMgr.Launch(m); err != nil {
			logger.Error("failed to launch plugin", "plugin", m.Name, "error", err)
		}
		if m.Schedule != "" {
			sched.Add(m.Name, m.Schedule, func() {
				bus.Publish(eventbus.Event{Type: "schedule.trigger", Source: m.Name})
			})
		}
	}

	sched.Start()
	defer sched.Stop()
	defer pluginMgr.StopAll()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	logger.Info("Internet Doctor started", "port", cfg.Server.Port, "ai_provider", cfg.AI.Provider)
	if err := srv.Start(ctx); err != nil {
		logger.Error("server error", "error", err)
	}
}
