package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/Nvnvgh/screen-manager/internal/api"
	"github.com/Nvnvgh/screen-manager/internal/auth"
	"github.com/Nvnvgh/screen-manager/internal/screen"
	"github.com/Nvnvgh/screen-manager/migrations"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	pgURL, mongoURL := os.Getenv("DATABASE_URL"), os.Getenv("MONGO_URL")
	if pgURL == "" || mongoURL == "" {
		return errors.New("DATABASE_URL and MONGO_URL are required")
	}
	if err := migrations.Up(pgURL); err != nil {
		return fmt.Errorf("migrate editors: %w", err)
	}
	startup, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	db, err := pgxpool.New(startup, pgURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Ping(startup); err != nil {
		return err
	}

	client, err := mongo.Connect(options.Client().ApplyURI(mongoURL).SetServerSelectionTimeout(4 * time.Second))
	if err != nil {
		return err
	}
	defer client.Disconnect(context.Background())
	store, err := screen.Open(startup, client.Database("screen_manager"))
	if err != nil {
		return fmt.Errorf("open screens: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", api.New(auth.Users{DB: db}, store))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		probe, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if db.Ping(probe) != nil || client.Ping(probe, nil) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	srv := http.Server{
		Addr:         ":8081",
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
