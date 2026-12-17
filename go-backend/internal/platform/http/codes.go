package httpapi

const (
	CodeSuccess            = 20000
	CodeError              = 40000
	CodeAccessTokenInvalid = 40001
	CodeRefreshInvalid     = 40002
	CodeValidationError    = 400
	CodePermissionDenied   = 403
	CodeNotFound           = 404
	CodeDuplicate          = 409
	CodeRateLimit          = 429
	CodeUnprocessable      = 422
	CodeInternalError      = 500
	CodeServiceUnavailable = 503
)
