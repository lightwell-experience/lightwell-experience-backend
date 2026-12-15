package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/labstack/echo/v4"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/config"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/db"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/handler"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/instrumentation"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/router"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/tasks/queue"
	"github.com/lightwell-experience/lightwell-experience-backend/pkg/tasks/worker"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog/log"
)

const (
	modeAPI        = "api"
	modeTaskWorker = "task-worker"
)

func main() {
	config.Load()
	config.ConfigureLogging()

	mode, err := runMode(os.Args)
	if err != nil {
		log.Fatal().Err(err).Msg("usage: lightwell-experience [api|task-worker]")
	}

	if err := connectDatabase(mode == modeTaskWorker); err != nil {
		log.Fatal().Err(err).Msg("Failed to connect to database.")
	}
	defer db.Close()

	reg := prometheus.NewRegistry()
	metrics := instrumentation.NewMetrics(reg)

	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		exit := make(chan os.Signal, 1)
		signal.Notify(exit, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		<-exit
		cancel()
	}()

	switch mode {
	case modeAPI:
		apiServer(ctx, &wg, metrics)
		metricsServer(ctx, &wg, metrics)
	case modeTaskWorker:
		pingServer(ctx, &wg)
		taskWorker(ctx, &wg, metrics)
	}

	wg.Wait()
}

func runMode(args []string) (string, error) {
	if len(args) < 2 {
		return modeAPI, nil
	}
	switch args[1] {
	case modeAPI, modeTaskWorker:
		if len(args) > 2 {
			return "", fmt.Errorf("unexpected argument %q", args[2])
		}
		return args[1], nil
	default:
		return "", fmt.Errorf("unknown command %q", args[1])
	}
}

func connectDatabase(required bool) error {
	connect, err := config.DatabaseConnection()
	if err != nil {
		return err
	}
	if !connect {
		if required {
			return fmt.Errorf("database host is empty")
		}
		log.Info().Msg("database host is empty, skipping database connection")
		return nil
	}
	return db.Connect()
}

func apiServer(ctx context.Context, wg *sync.WaitGroup, metrics *instrumentation.Metrics) {
	startServer(ctx, wg, "api", router.ConfigureEchoWithMetrics(metrics))
}

func pingServer(ctx context.Context, wg *sync.WaitGroup) {
	e := echo.New()
	e.HideBanner = true
	handler.RegisterPing(e)
	startServer(ctx, wg, "ping", e)
}

func startServer(ctx context.Context, wg *sync.WaitGroup, name string, e *echo.Echo) {
	wg.Add(2)

	go func() {
		defer wg.Done()
		if err := e.Start(":8000"); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("Failed to start server")
		}
		log.Info().Msgf("%s server stopped", name)
	}()

	go func() {
		defer wg.Done()
		<-ctx.Done()
		log.Info().Msgf("Caught context done, closing %s server.", name)
		if err := e.Shutdown(context.WithoutCancel(ctx)); err != nil {
			log.Fatal().Err(err).Msg("Failed to shut down server")
		}
	}()
}

func metricsServer(ctx context.Context, wg *sync.WaitGroup, metrics *instrumentation.Metrics) {
	wg.Add(2)

	cfg := config.Get().Metrics
	e := echo.New()
	e.HideBanner = true
	e.Add(http.MethodGet, cfg.Path, echo.WrapHandler(promhttp.HandlerFor(
		metrics.Registry(),
		promhttp.HandlerOpts{
			EnableOpenMetrics: true,
			Registry:          metrics.Registry(),
		},
	)))

	addr := fmt.Sprintf(":%d", cfg.Port)
	go func() {
		defer wg.Done()
		log.Info().Msgf("Starting metrics server on %s%s", addr, cfg.Path)
		if err := e.Start(addr); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("Failed to start metrics server")
		}
		log.Info().Msg("metricsServer stopped")
	}()

	go func() {
		defer wg.Done()
		<-ctx.Done()
		log.Info().Msg("Caught context done, closing metrics server.")
		if err := e.Shutdown(context.WithoutCancel(ctx)); err != nil {
			log.Fatal().Err(err).Msg("Failed to shut down metrics server")
		}
	}()
}

func taskWorker(ctx context.Context, wg *sync.WaitGroup, metrics *instrumentation.Metrics) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		pgqueue, err := queue.NewPgQueue(ctx, db.GetUrl())
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to create task queue")
		}
		defer pgqueue.Close()

		wrk := worker.NewTaskWorkerPool(&pgqueue, metrics)
		log.Info().Msg("Starting task worker with no registered task types")
		go wrk.StartWorkerPool(ctx)
		<-ctx.Done()
		wrk.Stop()
	}()
}
