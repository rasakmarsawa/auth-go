package handler

import (
	"database/sql"
	"net/http"

	"auth-go/internal/repository"
	"auth-go/internal/utils"

	"github.com/redis/go-redis/v9"
)

type healthStatus struct {
	Status   string            `json:"status"`
	Services map[string]string `json:"services"`
}

type HealthHandler struct {
	db   *sql.DB
	rdb  *redis.Client
}

func NewHealthHandler(db *sql.DB, rdb *redis.Client) *HealthHandler {
	return &HealthHandler{db: db, rdb: rdb}
}

func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) {
	services := map[string]string{}

	if err := repository.HealthCheckMySQL(h.db); err != nil {
		services["mysql"] = "disconnected"
	} else {
		services["mysql"] = "connected"
	}

	if err := repository.HealthCheckRedis(h.rdb); err != nil {
		services["redis"] = "disconnected"
	} else {
		services["redis"] = "connected"
	}

	utils.RespondSuccess(w, http.StatusOK, "", healthStatus{
		Status:   "ok",
		Services: services,
	})
}
