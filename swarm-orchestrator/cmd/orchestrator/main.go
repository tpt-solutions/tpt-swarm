package main

import (
	"context"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"github.com/tpt-swarm/swarm-orchestrator/internal/anomaly"
	"github.com/tpt-swarm/swarm-orchestrator/internal/auth"
	"github.com/tpt-swarm/swarm-orchestrator/internal/config"
	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
	"github.com/tpt-swarm/swarm-orchestrator/internal/federated"
	"github.com/tpt-swarm/swarm-orchestrator/internal/fleet"
	"github.com/tpt-swarm/swarm-orchestrator/internal/grpcserver"
	"github.com/tpt-swarm/swarm-orchestrator/internal/llm"
	"github.com/tpt-swarm/swarm-orchestrator/internal/mission"
	"github.com/tpt-swarm/swarm-orchestrator/internal/p2p"
	"github.com/tpt-swarm/swarm-orchestrator/internal/registry"
	"github.com/tpt-swarm/swarm-orchestrator/internal/sim"
	"github.com/tpt-swarm/swarm-orchestrator/internal/taskqueue"
	"github.com/tpt-swarm/swarm-orchestrator/internal/ws"
	pb "github.com/tpt-swarm/swarm-orchestrator/proto/gen"
)

func main() {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	zerolog.SetGlobalLevel(zerolog.InfoLevel)

	cfg := config.Load()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// --- Database ---
	database, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("database connection failed")
	}
	log.Info().Msg("database connected")
	sqlDB, _ := database.DB() // used by health endpoints

	// Migrate out-of-package models (taskqueue, mission).
	if err := database.AutoMigrate(
		&taskqueue.Task{},
		&mission.Mission{},
		&mission.MissionStep{},
	); err != nil {
		log.Fatal().Err(err).Msg("extended migration failed")
	}

	// --- LLM client (optional) ---
	llmClient, err := llm.NewFromEnv()
	if err != nil {
		log.Warn().Err(err).Msg("LLM provider configuration error — missions disabled")
	} else if llmClient != nil {
		log.Info().Str("provider", llmClient.Provider()).Str("model", llmClient.Model()).Msg("LLM client ready")
	}

	// Wire LLM into aggregator for FL insight, then start
	go aggregator.WithLLM(llmClient).Run()

	// --- WebSocket hub ---
	hub := ws.NewHub()

	// --- Federated aggregator channel ---
	fedUpdates := make(chan *db.ModelUpdate, 256)

	// --- gRPC server ---
	grpcSrv := grpcserver.New(database, hub, cfg.SkillStoragePath, fedUpdates, cfg.P2PAddr)
	grpcServer := grpc.NewServer()
	pb.RegisterRobotServiceServer(grpcServer, grpcSrv)
	pb.RegisterSkillServiceServer(grpcServer, grpcSrv)
	pb.RegisterFederatedServiceServer(grpcServer, grpcSrv)
	pb.RegisterFleetServiceServer(grpcServer, grpcSrv)
	reflection.Register(grpcServer)

	grpcLis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		log.Fatal().Err(err).Str("addr", cfg.GRPCAddr).Msg("gRPC listen failed")
	}
	go func() {
		log.Info().Str("addr", cfg.GRPCAddr).Msg("gRPC server listening")
		if err := grpcServer.Serve(grpcLis); err != nil {
			log.Error().Err(err).Msg("gRPC server error")
		}
	}()

	// --- FedAvg aggregator (LLM wired after client is created below) ---
	aggregator := federated.NewAggregator(database, fedUpdates, cfg.SkillStoragePath)
	log.Info().Msg("federated aggregator running")

	// --- Anomaly monitor ---
	go anomaly.NewMonitor(database, hub).Run(ctx)

	// --- P2P gossip server ---
	p2pSrv, err := p2p.NewServer(ctx, cfg.P2PAddr)
	if err != nil {
		log.Warn().Err(err).Msg("P2P server failed to start (non-fatal)")
	} else {
		log.Info().Strs("addrs", p2pSrv.Addrs()).Msg("P2P gossip server listening")
		go p2pSrv.HealthTicker(ctx, hub.Broadcast)
	}

	// --- HTTP/Echo server ---
	e := echo.New()
	e.HideBanner = true
	e.Use(middleware.Recover())

	// CORS: restrict origins in production via CORS_ALLOW_ORIGINS env var
	// (comma-separated list). Defaults to "*" for local dev.
	allowOrigins := []string{"*"}
	if raw := strings.TrimSpace(os.Getenv("CORS_ALLOW_ORIGINS")); raw != "" {
		allowOrigins = strings.Split(raw, ",")
		for i := range allowOrigins {
			allowOrigins[i] = strings.TrimSpace(allowOrigins[i])
		}
	}
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: allowOrigins,
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Content-Type", "X-API-Key"},
	}))

	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogURI:    true,
		LogStatus: true,
		LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
			log.Info().Str("uri", v.URI).Int("status", v.Status).Msg("request")
			return nil
		},
	}))

	// API key gate applied to all routes (no-op when API_KEY env var is unset).
	e.Use(auth.APIKeyMiddleware())

	fleet.NewHandler(database, hub).Register(e)
	registry.NewHandler(database, cfg.SkillStoragePath).Register(e)
	federated.NewHandler(database).Register(e)
	sim.NewHandler().Register(e)
	taskqueue.NewHandler(database).Register(e)
	mission.NewHandler(database, llmClient).Register(e)

	e.GET("/health", func(c echo.Context) error {
		return c.JSON(200, map[string]string{"status": "ok"})
	})
	e.GET("/healthz", func(c echo.Context) error {
		if err := sqlDB.PingContext(c.Request().Context()); err != nil {
			return c.JSON(503, map[string]string{"status": "degraded", "reason": "database"})
		}
		return c.JSON(200, map[string]string{"status": "ok"})
	})
	e.GET("/readyz", func(c echo.Context) error {
		if err := sqlDB.PingContext(c.Request().Context()); err != nil {
			return c.JSON(503, map[string]string{"status": "not_ready"})
		}
		return c.JSON(200, map[string]string{"status": "ready"})
	})

	go func() {
		log.Info().Str("addr", cfg.HTTPAddr).Msg("HTTP server listening")
		if err := e.Start(cfg.HTTPAddr); err != nil {
			log.Info().Msg("HTTP server shut down")
		}
	}()

	<-ctx.Done()
	log.Info().Msg("shutting down orchestrator")
	grpcServer.GracefulStop()
	e.Shutdown(context.Background())
}
