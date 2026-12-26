package plugin

import (
	"context"
	"net/http"
	"time"

	"github.com/SinghimL/cpa-azure-translator/internal/management"
	"github.com/SinghimL/cpa-azure-translator/internal/protocol"
	"github.com/SinghimL/cpa-azure-translator/internal/translator"
)

const lookupRoute = "/azure-translator/languages"

// Only one refresh can run at a time. settingsMu guards this state, never
// the network request. A completed refresh cannot overwrite newer settings.
type refreshJob struct{ cancel context.CancelFunc }
type savedCatalog struct {
	entries translator.Catalog
	updated string
}

var refreshing *refreshJob
var catalogs = make(map[string]savedCatalog)

func clearLanguages() {
	if refreshing != nil {
		refreshing.cancel()
		refreshing = nil
	}
	clear(catalogs)
}
func catalogResponse(endpoint string) []byte {
	data := catalogs[endpoint]
	if data.entries == nil {
		data.entries = management.Bundled
	}
	return result(200, protocol.Object{"translation": data.entries, "updated": data.updated, "endpoint": endpoint})
}

func handleLanguages(method string, body []byte, transport http.RoundTripper) []byte {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if !running {
		return result(503, protocol.Object{})
	}
	cfg, err := management.Load()
	if err != nil {
		return result(500, protocol.Object{})
	}
	if method == "GET" {
		return catalogResponse(cfg.Endpoint)
	}
	if method != "POST" || len(body) > 128 {
		return result(400, protocol.Object{})
	}
	value, ok := protocol.Decode(body)
	fields, _ := value.(protocol.Object)
	if !ok || len(fields) != 1 || fields["endpoint"] != cfg.Endpoint || !translator.ValidEndpoint(cfg.Endpoint) || refreshing != nil {
		return result(409, protocol.Object{})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	job := &refreshJob{cancel}
	refreshing = job
	entries := func() translator.Catalog {
		settingsMu.Unlock()
		defer settingsMu.Lock()
		return translator.FetchLanguages(ctx, cfg.Endpoint, transport)
	}()
	if refreshing != job {
		return result(409, protocol.Object{})
	}
	refreshing = nil
	current, err := management.Load()
	if !running || err != nil || current.Endpoint != cfg.Endpoint {
		return result(409, protocol.Object{})
	}
	if entries == nil {
		return result(502, protocol.Object{})
	}
	catalogs[cfg.Endpoint] = savedCatalog{entries, time.Now().UTC().Format(time.RFC3339)}
	return catalogResponse(cfg.Endpoint)
}
