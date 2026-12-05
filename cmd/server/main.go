package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"school-management-system/internal/app"
	"school-management-system/internal/config"
	"school-management-system/internal/cron"
	"school-management-system/internal/database"
)

func main() {
	cfg := config.LoadConfig()
	log.Printf("Configuration loaded successfully. Target address: %s", cfg.ServerAddress)

	db, err := database.ConnectDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Critical error: Failed to connect to the database: %v", err)
	}
	defer db.Close()

	if err := database.RunMigrations(db, "internal/database/migrations"); err != nil {
		log.Fatalf("Critical error: database migration failed: %v", err)
	}

	application, err := app.New(db, cfg, app.DefaultOptions())
	if err != nil {
		log.Fatalf("Critical error: failed to start the application: %v", err)
	}

	if cfg.AdminEmail == "" || cfg.AdminPassword == "" {
		log.Println("ADMIN_EMAIL / ADMIN_PASSWORD not set: skipping initial admin creation")
	} else if err := application.Users.EnsureAdmin(cfg.AdminName, cfg.AdminEmail, cfg.AdminPassword); err != nil {
		log.Fatalf("Critical error: could not create the initial admin: %v", err)
	}

	srv := &http.Server{
		Addr:              cfg.ServerAddress,
		Handler:           application.Handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cron.NewScheduler(application.Proxy).Start(ctx)

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	log.Printf("School Management System initialized successfully! Starting server on %s...", cfg.ServerAddress)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("Server failed to start: %v", err)
	}
}
