package protocol

import (
	"fmt"
	"regexp"
	"strconv"
)

// Message contains an OpenAI error body. CPA passes valid JSON error text
// through; the other fields remain available to the native host.
type Failure struct {
	Code    string `json:"code"`
	Status  int    `json:"http_status"`
	Message string `json:"message"`
	Retry   int    `json:"retry_after_seconds,omitempty"`
}

func Fail(status int, code, message, param string) *Failure {
	kind := "invalid_request_error"
	if status >= 500 {
		kind = "server_error"
	} else if status == 429 {
		kind = "rate_limit_error"
	}
	var field any
	if param != "" {
		field = param
	}
	body := Object{"error": Object{"type": kind, "code": code, "message": message, "param": field}}
	return &Failure{Code: code, Status: status, Message: string(Encode(body))}
}
func Invalid(key string) *Failure { return Fail(400, "invalid_request", "Invalid request.", key) }
func badPayload(key string) *Failure {
	return Fail(400, "invalid_payload", "Invalid translation payload.", key)
}
func badLanguage(key string) *Failure {
	return Fail(400, "invalid_language", "Invalid language code.", key)
}
func TooLarge() *Failure {
	return Fail(413, "request_too_large", "Reduce the batch size.", "")
}
func UnknownModel() *Failure { return Fail(404, "model_not_found", "Unknown model.", "model") }
func UnsupportedStream() *Failure {
	return Fail(400, "unsupported_stream", "Only stream=false is supported.", "stream")
}
func UpstreamError() *Failure {
	return Fail(502, "upstream_error", "Invalid translation service response.", "")
}
func Unavailable() *Failure {
	return Fail(503, "upstream_unavailable", "Translation service unavailable.", "")
}
func Timeout() *Failure { return Fail(504, "upstream_timeout", "Translation service timed out.", "") }

var retryPattern = regexp.MustCompile(`^[0-9]{1,6}$`)

func MapError(status int, data []byte, retry string) *Failure {
	var code string
	if status == 400 || status == 403 {
		if v, ok := Decode(data); ok {
			box, _ := v.(Object)
			detail, _ := box["error"].(Object)
			code = fmt.Sprint(detail["code"])
		}
	}
	switch status {
	case 403:
		if code == "403001" {
			return Fail(429, "insufficient_quota", "Free translation quota exhausted.", "")
		}
		fallthrough
	case 401:
		return Fail(502, "upstream_auth_error", "Translation service credentials rejected.", "")
	case 429:
		f := Fail(429, "rate_limit_exceeded", "Try later.", "")
		if retryPattern.MatchString(retry) {
			f.Retry, _ = strconv.Atoi(retry)
		}
		return f
	case 413:
		return TooLarge()
	case 400:
		switch code {
		case "400050", "400072", "400077":
			return TooLarge()
		case "400003", "400006", "400019", "400023", "400035", "400036":
			return badLanguage("")
		case "400005", "400020":
			return badPayload("items")
		}
	case 408, 504:
		return Timeout()
	}
	if status >= 500 {
		return Unavailable()
	}
	return UpstreamError()
}
