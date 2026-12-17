package system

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

func permissionDeniedError(message string) *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusForbidden, httpapi.CodePermissionDenied, message)
}

// businessError 对齐 FastAPI BusinessError：HTTP 200 承载业务错误码 400。
func businessError(message string) *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusOK, httpapi.CodeValidationError, message)
}

func unprocessableError() *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusUnprocessableEntity, httpapi.CodeUnprocessable, "请求参数验证失败")
}

func serviceUnavailableError(message string) *httpapi.APIError {
	return httpapi.NewAPIError(http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable, message)
}

func writeAPIError(w http.ResponseWriter, err error) {
	var apiError *httpapi.APIError
	if errors.As(err, &apiError) {
		httpapi.WriteAPIError(w, apiError)
		return
	}
	httpapi.WriteError(w, http.StatusInternalServerError, httpapi.CodeInternalError, "服务器内部错误")
}

func batchFailureFromError(err error, objectID, objectName, deleteFailedMessage string) *BatchDeleteFailure {
	var apiError *httpapi.APIError
	if errors.As(err, &apiError) {
		switch apiError.StatusCode {
		case http.StatusForbidden:
			return &BatchDeleteFailure{
				ObjectID:   objectID,
				ObjectName: objectName,
				ErrorCode:  "PERMISSION_DENIED",
				Message:    apiError.Message,
				Retryable:  false,
			}
		case http.StatusNotFound:
			return &BatchDeleteFailure{
				ObjectID:   objectID,
				ObjectName: objectName,
				ErrorCode:  "NOT_FOUND",
				Message:    apiError.Message,
				Retryable:  false,
			}
		}
	}
	return &BatchDeleteFailure{
		ObjectID:   objectID,
		ObjectName: objectName,
		ErrorCode:  "DELETE_FAILED",
		Message:    deleteFailedMessage,
		Retryable:  true,
	}
}
