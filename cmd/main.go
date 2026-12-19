package main

import (
	"log"

	"auth-go/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	log.Printf("auth service starting (env=%s, port=%s)", cfg.AppEnv, cfg.AppPort)
}
