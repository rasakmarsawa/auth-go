package utils

import (
	"encoding/json"
	"net/http"

	"auth-go/internal/model"
)

func WriteJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func SuccessResponse(status int, message string, data interface{}) model.Response {
	return model.Response{
		Success: true,
		Message: message,
		Data:    data,
	}
}

func ErrorResponse(status int, message, errorCode string) model.ErrorResponse {
	return model.ErrorResponse{
		Success:   false,
		Message:   message,
		ErrorCode: errorCode,
	}
}

func RespondError(w http.ResponseWriter, status int, message, errorCode string) {
	WriteJSON(w, status, ErrorResponse(status, message, errorCode))
}

func RespondSuccess(w http.ResponseWriter, status int, message string, data interface{}) {
	WriteJSON(w, status, SuccessResponse(status, message, data))
}
