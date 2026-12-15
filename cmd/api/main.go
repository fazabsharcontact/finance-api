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

	"encoding/json"
	"finance-api/internal/middleware"

	"finance-api/internal/config"
	"finance-api/internal/database"
	"finance-api/internal/handler"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("KONFIGURASI TIDAK VALID: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("GAGAL KONEKSI DATABASE: %v", err)
	}
	defer pool.Close()

	mux := http.NewServeMux()
	healthHandler := handler.NewHealthHandler(pool)
	mux.HandleFunc("GET /health", healthHandler.Check)

	authHandler := handler.NewAuthHandler(pool, cfg.JWTSecret)
	mux.HandleFunc("POST /auth/register", authHandler.Register)
	mux.HandleFunc("POST /auth/login", authHandler.Login)

	jwtMW := middleware.JWTAuth(cfg.JWTSecret)
	mux.Handle("GET /auth/me", jwtMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := middleware.UserIDFromContext(r.Context())
		if !ok {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"user_id": userID})
	})))

	txHandler := handler.NewTransactionHandler(pool)
	mux.Handle("POST /transactions", jwtMW(http.HandlerFunc(txHandler.Create)))
	mux.Handle("GET /transactions", jwtMW(http.HandlerFunc(txHandler.List)))
	mux.Handle("DELETE /transactions/{id}", jwtMW(http.HandlerFunc(txHandler.Delete)))
	mux.Handle("GET /summary", jwtMW(http.HandlerFunc(txHandler.Summary)))

	srv := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("SERVER BERJALAN DI http://localhost:%s", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("SERVER ERROR: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("MEMATIKAN SHUTDOWN DENGAN GRACEFUL SHUTDOWN...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("GAGAL SHUTDOWN DENGAN BERSIH: %v", err)
	}
}
