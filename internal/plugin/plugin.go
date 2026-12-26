package plugin

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/SinghimL/cpa-azure-translator/internal/management"
	"github.com/SinghimL/cpa-azure-translator/internal/protocol"
	"github.com/SinghimL/cpa-azure-translator/internal/translator"
	"github.com/SinghimL/cpa-azure-translator/internal/version"
)

const schemaVersion = 16

type service struct {
	azure  *translator.Client
	ctx    context.Context
	cancel context.CancelFunc
}

var active atomic.Pointer[service]
var slots = make(chan struct{}, 8)

func Shutdown() {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	running = false
	clearLanguages()
	stopService()
}
func stopService() {
	if old := active.Swap(nil); old != nil {
		old.cancel()
		old.azure.CloseIdleConnections()
	}
}

func register(a *translator.Client) []byte {
	running = true
	setService(a)
	return registration()
}
func setService(a *translator.Client) {
	if a == nil {
		stopService()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	if old := active.Swap(&service{a, ctx, cancel}); old != nil {
		old.cancel()
		old.azure.CloseIdleConnections()
	}
}

func registration() []byte {
	return success(protocol.Object{
		"schema_version": schemaVersion,
		"metadata": protocol.Object{
			"Name":             "Azure Translator",
			"Version":          version.Version,
			"Author":           "SinghimL",
			"GitHubRepository": "https://github.com/SinghimL/cpa-azure-translator",
			"Logo":             management.LogoURI,
		},
		"capabilities": protocol.Object{
			"management_api": true, "model_registrar": true, "model_router": true, "executor": true, "executor_model_scope": "static",
			"executor_input_formats": []string{"chat-completions"}, "executor_output_formats": []string{"chat-completions"},
		},
	})
}

func success(v any) []byte { return protocol.Encode(protocol.Object{"ok": true, "result": v}) }
func reject(f *protocol.Failure) []byte {
	return protocol.Encode(protocol.Object{"ok": false, "error": f})
}
func OversizeRPC(method string) []byte {
	if method == "model.route" {
		return success(protocol.Object{"Handled": false})
	}
	return reject(protocol.TooLarge())
}
func chat(format string) bool { return format == "openai" || format == "chat-completions" }

func Dispatch(method string, raw []byte) []byte {
	switch method {
	case "plugin.register", "plugin.reconfigure":
		var req struct {
			Schema int `json:"schema_version"`
		}
		if json.Unmarshal(raw, &req) != nil || req.Schema < schemaVersion {
			return reject(protocol.Fail(400, "schema_mismatch", "Expected CLIProxyAPI schema 16 or newer.", ""))
		}
		settingsMu.Lock()
		defer settingsMu.Unlock()
		cfg, err := management.Load()
		if err != nil {
			return register(nil)
		}
		return register(translator.New(cfg.Key, cfg.Region, cfg.Endpoint, nil))
	case "management.register":
		return routes()
	case "management.handle":
		return handleSettings(raw)
	case "plugin.quiesce", "plugin.shutdown":
		Shutdown()
		return success(protocol.Object{})
	case "model.register":
		return success(protocol.Object{"Provider": protocol.Model, "Models": []protocol.Object{{
			"ID": protocol.Model, "Object": "model", "OwnedBy": protocol.Model, "Type": protocol.Model, "DisplayName": "Azure Translator",
			"SupportedGenerationMethods": []string{"chat"}, "UserDefined": true,
		}}})
	case "model.route":
		// Decode only the routing fields. Never forward CPA headers, auth or context.
		var req struct{ RequestedModel, SourceFormat, Alt string }
		if json.Unmarshal(raw, &req) == nil && req.RequestedModel == protocol.Model && chat(req.SourceFormat) && req.Alt == "" {
			return success(protocol.Object{"Handled": true, "TargetKind": "self"})
		}
		return success(protocol.Object{"Handled": false})
	case "executor.identifier":
		return success(protocol.Object{"identifier": protocol.Model})
	case "executor.execute_stream":
		return reject(protocol.UnsupportedStream())
	case "executor.execute":
		var req struct {
			Model, Format, SourceFormat, Alt string
			Stream                           bool
			Payload                          []byte
		}
		if json.Unmarshal(raw, &req) != nil {
			return reject(protocol.Invalid(""))
		}
		if req.Model != protocol.Model {
			return reject(protocol.UnknownModel())
		}
		if req.Stream {
			return reject(protocol.UnsupportedStream())
		}
		if !chat(req.SourceFormat) || !chat(req.Format) || req.Alt != "" {
			return reject(protocol.Invalid("format"))
		}
		s := active.Load()
		if s == nil {
			return reject(protocol.Fail(503, "configuration_error", "Translation is not configured.", ""))
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			return reject(protocol.Unavailable())
		}
		return s.complete(req.Payload)
	default:
		return reject(protocol.Fail(501, "not_implemented", "Unsupported plugin method.", ""))
	}
}

func traceID() string {
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

func (s *service) complete(raw []byte) []byte {
	b, f := protocol.Parse(raw)
	if f != nil {
		return reject(f)
	}
	trace := traceID()
	var lines []string
	metered := new(int)
	if len(b.Lines) > 0 {
		lines, metered, f = s.azure.Translate(s.ctx, b, trace)
		if f != nil {
			return reject(f)
		}
	}
	inner := protocol.Encode(protocol.Object{"items": b.Restore(lines)})
	payload := protocol.Encode(protocol.Object{
		"id": "chatcmpl-" + strings.ReplaceAll(trace, "-", ""), "model": protocol.Model,
		"object": "chat.completion", "created": time.Now().Unix(),
		"choices": []protocol.Object{{"index": 0, "finish_reason": "stop",
			"message": protocol.Object{"role": "assistant", "content": string(inner)}}},
	})
	result := protocol.Object{"Payload": payload, "Headers": http.Header{"X-Request-Id": {trace}, "Cache-Control": {"no-store"}}}
	if metered != nil {
		result["usage_measurements"] = []protocol.Object{{"name": "metered_chars", "unit": "characters", "value": *metered}}
	}
	return success(result)
}
