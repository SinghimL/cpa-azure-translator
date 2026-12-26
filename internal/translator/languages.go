package translator

import (
	"context"
	"io"
	"net/http"
	"strings"
	"unicode"

	"github.com/SinghimL/cpa-azure-translator/internal/protocol"
)

const catalogLimit = 256 << 10

type Catalog map[string]protocol.Object

func ParseCatalog(data []byte) Catalog {
	if len(data) > catalogLimit {
		return nil
	}
	v, ok := protocol.Decode(data)
	root, _ := v.(protocol.Object)
	entries, _ := root["translation"].(protocol.Object)
	if !ok || len(entries) == 0 || len(entries) > 1024 {
		return nil
	}
	result := make(Catalog, len(entries))
	for code, raw := range entries {
		item, _ := raw.(protocol.Object)
		name, _ := item["name"].(string)
		native, _ := item["nativeName"].(string)
		direction, _ := item["dir"].(string)
		if !protocol.ValidLanguage(code) || !validLabel(name) || !validLabel(native) || (direction != "ltr" && direction != "rtl") {
			return nil
		}
		result[code] = protocol.Object{"name": name, "nativeName": native, "dir": direction}
	}
	return result
}
func validLabel(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= 256 && strings.IndexFunc(s, unicode.IsControl) == -1
}

func FetchLanguages(ctx context.Context, endpoint string, transport http.RoundTripper) Catalog {
	base, ok := strings.CutSuffix(endpoints[endpoint], "/translate")
	if !ok {
		return nil
	}
	// New request with no client headers, credentials, text or search terms.
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/languages?api-version=3.0&scope=translation", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept-Language", "en")
	client := azureHTTPClient(transport)
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, catalogLimit+1))
	if err != nil {
		return nil
	}
	return ParseCatalog(data)
}
