package plugin

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/SinghimL/cpa-azure-translator/internal/management"
	"github.com/SinghimL/cpa-azure-translator/internal/protocol"
	"github.com/SinghimL/cpa-azure-translator/internal/translator"
)

const (
	resourcePath = "/v0/resource/plugins/azure-translator/settings"
	route        = "/azure-translator/settings"
	adminPath    = "/v0/management" + route
)

var settingsMu sync.Mutex
var running bool

func routes() []byte {
	return success(protocol.Object{
		"routes": []protocol.Object{
			{"Method": "GET", "Path": route}, {"Method": "PUT", "Path": route},
			{"Method": "GET", "Path": lookupRoute}, {"Method": "POST", "Path": lookupRoute},
		},
		"resources": []protocol.Object{{"Path": "/settings", "Menu": "Azure Translator", "Description": "Configure Azure Translator"}}})
}
func reply(status int, content string, body []byte) []byte {
	h := http.Header{"Content-Type": {content}, "Cache-Control": {"no-store"}, "X-Content-Type-Options": {"nosniff"},
		"Referrer-Policy": {"no-referrer"}, "Content-Security-Policy": {"default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; connect-src 'self'; frame-ancestors 'self'; base-uri 'none'; form-action 'none'"}}
	return success(protocol.Object{"StatusCode": status, "Headers": h, "Body": body})
}
func result(status int, v protocol.Object) []byte {
	return reply(status, "application/json", protocol.Encode(v))
}

func handleSettings(raw []byte) []byte {
	var req struct {
		Method, Path string
		Headers      http.Header
		Body         []byte
	}
	if json.Unmarshal(raw, &req) != nil {
		return result(400, protocol.Object{})
	}
	if req.Path == resourcePath && req.Method == "GET" {
		return reply(200, "text/html; charset=utf-8", management.Page)
	}
	lookup := req.Path == "/v0/management"+lookupRoute && (req.Method == "GET" || req.Method == "POST")
	if !lookup && (req.Path != adminPath || (req.Method != "GET" && req.Method != "PUT")) {
		return result(404, protocol.Object{})
	}
	// CPA validates the management credential before dispatching this route.
	// The public resource above never serves state or accepts a write.
	if strings.TrimSpace(req.Headers.Get("Authorization")) == "" && strings.TrimSpace(req.Headers.Get("X-Management-Key")) == "" {
		return result(401, protocol.Object{})
	}
	if lookup {
		return handleLanguages(req.Method, req.Body, nil)
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if !running {
		return result(503, protocol.Object{})
	}
	s, err := management.Load()
	if err != nil {
		return result(500, protocol.Object{})
	}
	if req.Method == "PUT" {
		var valid bool
		s, valid = management.Parse(req.Body, s)
		if !valid {
			return result(400, protocol.Object{})
		}
		if management.Save(s) != nil {
			return result(500, protocol.Object{})
		}
		setService(translator.New(s.Key, s.Region, s.Endpoint, nil))
	}
	return result(200, protocol.Object{"endpoint": s.Endpoint, "region": s.Region, "hasKey": s.Key != "", "configured": active.Load() != nil})
}
