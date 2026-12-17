package information

import (
	"errors"
	"net/http"

	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

func validationError(message string) *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusBadRequest, httpapi.CodeValidationError, message)
}

func notFoundError(message string) *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusNotFound, httpapi.CodeNotFound, message)
}

func unprocessableError() *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusUnprocessableEntity, httpapi.CodeUnprocessable, "请求参数验证失败")
}

func serviceUnavailableError(message string) *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable, message)
}

func writeAPIError(writer http.ResponseWriter, err error) {
	var apiError *httpapi.APIError
	if errors.As(err, &apiError) {
		httpapi.WriteAPIError(writer, apiError)
		return
	}
	httpapi.WriteError(writer, http.StatusInternalServerError, httpapi.CodeInternalError, "服务器内部错误")
}
