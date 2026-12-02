package errors

const (
	AppUnavailable          = "APP_UNAVAILABLE"
	AppNotOwned             = "APP_NOT_OWNED"
	OwnedButNotServed       = "OWNED_BUT_NOT_SERVED"
	SessionExpired          = "SESSION_EXPIRED"
	Needs2FA                = "NEEDS_2FA"
	BadCredentials          = "BAD_CREDENTIALS"
	TransientStoreError     = "TRANSIENT_STORE_ERROR"
	AppleServiceChanged     = "APPLE_SERVICE_CHANGED"
	AppleAuthUnavailable    = "APPLE_AUTH_UNAVAILABLE"
	SAPCacheDenied          = "SAP_CACHE_DENIED"
	StoreForbidden          = "STORE_FORBIDDEN"
	DeviceNotFound          = "DEVICE_NOT_FOUND"
	DeviceDiscoveryFailed   = "DEVICE_DISCOVERY_FAILED"
	DeviceLocked            = "DEVICE_LOCKED"
	DeviceNotPaired         = "DEVICE_NOT_PAIRED"
	EnvMissingDeviceStack   = "ENV_MISSING_DEVICE_STACK"
	AccountMismatchOnDevice = "ACCOUNT_MISMATCH_ON_DEVICE"
	InstallFailed           = "INSTALL_FAILED"
	Internal                = "INTERNAL"
	NotLoggedIn             = "NOT_LOGGED_IN"
	Cancelled               = "CANCELLED"
	DiskFull                = "DISK_FULL"
	InvalidPath             = "INVALID_PATH"
	IncompatibleOS          = "INCOMPATIBLE_OS"
)

// E is the domain error used inside Core. rpc.Server converts it to the
// wire Error type so Apple/go-ios text never leaks unredacted.
type E struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Hint      string `json:"hint,omitempty"`
	Retryable bool   `json:"retryable,omitempty"`
	Raw       string `json:"raw,omitempty"`
}

func (e *E) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Code + ": " + e.Message
	}
	return e.Code
}

func New(code, message string) *E {
	return &E{Code: code, Message: message}
}

func (e *E) WithRaw(raw string) *E {
	e.Raw = Redact(raw)
	return e
}

func (e *E) WithHint(hint string) *E {
	e.Hint = hint
	return e
}

func (e *E) WithRetry() *E {
	e.Retryable = true
	return e
}
