package rpc

import "encoding/json"

const Version = "0.2.0"

// Request is one NDJSON line from the client.
type Request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response is a request-correlated reply. Events never carry an id.
type Response struct {
	ID     json.RawMessage `json:"id"`
	OK     bool            `json:"ok"`
	Result any             `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Event is a one-way notification (progress, 2FA prompt, log).
type Event struct {
	Event  string `json:"event"`
	Params any    `json:"params,omitempty"`
}

// Error is the domain error that crosses the Core/UI boundary.
type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Hint      string `json:"hint,omitempty"`
	Retryable bool   `json:"retryable,omitempty"`
	Raw       string `json:"raw,omitempty"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Code + ": " + e.Message
	}
	return e.Code
}
