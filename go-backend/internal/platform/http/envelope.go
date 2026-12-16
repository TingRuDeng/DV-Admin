package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
)

type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

type APIError struct {
	StatusCode int
	Code       int
	Message    string
	RetryAfter int
}

func (e *APIError) Error() string {
	return e.Message
}

func NewAPIError(statusCode, code int, message string) *APIError {
	return &APIError{StatusCode: statusCode, Code: code, Message: message}
}

func WriteJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func WriteSuccess(w http.ResponseWriter, data any) {
	WriteSuccessMessage(w, "success", data)
}

func WriteSuccessMessage(w http.ResponseWriter, message string, data any) {
	WriteJSON(w, http.StatusOK, Envelope{
		Code:    CodeSuccess,
		Message: message,
		Data:    data,
	})
}

func WriteError(w http.ResponseWriter, statusCode, code int, message string) {
	WriteJSON(w, statusCode, Envelope{
		Code:    code,
		Message: message,
		Data:    nil,
	})
}

func WriteAPIError(w http.ResponseWriter, err *APIError) {
	if err == nil {
		return
	}
	if err.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(err.RetryAfter))
	}
	WriteError(w, err.StatusCode, err.Code, err.Message)
}
