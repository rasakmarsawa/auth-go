package main

import (
	"log"

	"auth-go/internal/config"
	"auth-go/internal/repository"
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

	log.Println("auth service initialized successfully")
}
