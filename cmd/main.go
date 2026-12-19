package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"auth-go/internal/config"
	"auth-go/internal/handler"
	"auth-go/internal/middleware"
	"auth-go/internal/repository"
	"auth-go/internal/service"
	"auth-go/internal/utils"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	log.Printf("auth service starting (env=%s, port=%s)", cfg.AppEnv, cfg.AppPort)

	db, err := repository.NewMySQL(cfg)
	if err != nil {
		log.Fatalf("failed to connect to mysql: %v", err)
	}
	defer db.Close()

	if err := repository.MigrateMySQL(cfg, "migrations"); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}
	log.Println("database migrations applied")

	if err := repository.HealthCheckMySQL(db); err != nil {
		log.Fatalf("mysql healthcheck failed: %v", err)
	}
	log.Println("mysql connected")

	rdb, err := repository.NewRedis(cfg)
	if err != nil {
		log.Fatalf("failed to connect to redis: %v", err)
	}
	defer rdb.Close()

	if err := repository.HealthCheckRedis(rdb); err != nil {
		log.Fatalf("redis healthcheck failed: %v", err)
	}
	log.Println("redis connected")

	userRepo := repository.NewUserRepository(db)
	tokenStore := repository.NewRedisTokenStore(rdb)
	verificationRepo := repository.NewVerificationRepository(rdb)
	jwtManager := utils.NewJWTManager(cfg)
	emailSender := service.NewEmailSender(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPassword, cfg.SMTPFrom)

	authService := service.NewAuthService(userRepo, tokenStore, verificationRepo, jwtManager, emailSender, cfg.FrontendURL)
	authHandler := handler.NewAuthHandler(authService, cfg)
	authMiddleware := middleware.NewAuthMiddleware(jwtManager, tokenStore)
	verificationMiddleware := middleware.NewEmailVerificationMiddleware(verificationRepo, cfg)
	corsMiddleware := middleware.NewCORSMiddleware(cfg)
	healthHandler := handler.NewHealthHandler(db, rdb)

	router := chi.NewRouter()
	router.Use(corsMiddleware.Handler)
	router.Use(chimiddleware.Logger)
	router.Use(chimiddleware.Recoverer)

	router.Get("/health", healthHandler.Health)

	// Public routes (no auth/verification middleware).
	authHandler.RegisterRoutes(router)

	// /register requires email verification credential (consumed by middleware).
	router.Method("POST", "/api/v1/auth/register", verificationMiddleware.RequireVerification(http.HandlerFunc(authHandler.Register)))

	// Protected routes require valid JWT + Redis check.
	router.Method("POST", "/api/v1/auth/logout", authMiddleware.RequireAuth(http.HandlerFunc(authHandler.Logout)))
	router.Method("GET", "/api/v1/auth/me", authMiddleware.RequireAuth(http.HandlerFunc(authHandler.Me)))
	router.Method("POST", "/api/v1/auth/change-password", authMiddleware.RequireAuth(http.HandlerFunc(authHandler.ChangePassword)))

	srv := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("listening on :%s", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt)
	<-quit

	log.Println("shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("server forced to shutdown: %v", err)
	}
	log.Println("server exited")
}
