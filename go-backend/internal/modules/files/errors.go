package files

import (
	"errors"
	"net/http"

	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

func validationError(message string) *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusBadRequest, httpapi.CodeValidationError, message)
}

func permissionDeniedError(message string) *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusForbidden, httpapi.CodePermissionDenied, message)
}

func writeAPIError(writer http.ResponseWriter, err error) {
	var apiError *httpapi.APIError
	if errors.As(err, &apiError) {
		httpapi.WriteAPIError(writer, apiError)
		return
	}
	httpapi.WriteError(writer, http.StatusInternalServerError, httpapi.CodeInternalError, "服务器内部错误")
}
