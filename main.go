// @title Northwind API
// @version 1.0
// @description RESTful API for Northwind database
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Di Swagger UI cukup tempel access_token; prefix Bearer ditambahkan otomatis. Client lain mengirim Authorization: Bearer <access_token>.
package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "northwind-api/docs"

	"northwind-api/internal/config"
	"northwind-api/internal/logging"
	"northwind-api/internal/postgres"
	"northwind-api/internal/routes"
	"northwind-api/internal/server"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"github.com/rs/zerolog/log"
)

func main() {
	// 1) Load env
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Warn().Msg(".env tidak dapat dimuat, menggunakan environment proses")
	}

	// 2) Config & dependencies
	cfg := config.LoadConfig()
	connectCtx, cancelConnect := context.WithTimeout(context.Background(), 20*time.Second)
	db, err := postgres.Open(connectCtx, cfg.DatabaseURL)
	cancelConnect()
	if err != nil {
		log.Fatal().Err(err).Msg("database belum siap")
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Error().Err(err).Msg("closing DB")
		}
	}()
	checkCtx, cancelCheck := context.WithTimeout(context.Background(), 10*time.Second)
	err = postgres.Validate(checkCtx, db)
	if err == nil {
		err = config.ValidateSchema(checkCtx, db)
	}
	cancelCheck()
	if err != nil {
		log.Fatal().Msg("skema PostgreSQL belum siap; periksa DB_PATH_NEON dan versi migrasi")
	}
	log.Info().Msg("skema PostgreSQL siap")

	logPath := ""
	if cfg.Env() != "production" {
		logPath = "app.log"
	}
	if logFile := logging.InitLogger(logPath); logFile != nil {
		defer func() {
			if err := logFile.Close(); err != nil {
				log.Error().Err(err).Msg("closing log file")
			}
		}()
	}

	// 3) Build engine
	if v := os.Getenv("GIN_MODE"); v != "" {
		gin.SetMode(v)
	}
	engine := server.NewEngine()

	// Healthcheck
	engine.GET("/healthz", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	// Register versioned routes (+ swagger non-prod, + auth gate inside)
	routes.Register(engine, routes.Deps{
		DB:        db,
		Config:    cfg,
		JWTSecret: cfg.JWTSecret,
	})

	// 4) HTTP server
	addr := net.JoinHostPort(os.Getenv("BIND_HOST"), cfg.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      engine,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// 5) Run & graceful shutdown
	log.Info().Msgf("Server running at http://%s (env=%s api=%s)", srv.Addr, cfg.Env(), cfg.APIVer())

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("listen")
		}
	}()

	// Wait for interrupt
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	log.Info().Msg("Shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("graceful shutdown failed; forcing close")
		_ = srv.Close()
	}
	log.Info().Msg("Server exited")
}
