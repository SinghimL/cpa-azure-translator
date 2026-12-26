package translator

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/SinghimL/cpa-azure-translator/internal/protocol"
)

// Only Microsoft Translator origins can receive a subscription key.
var endpoints = map[string]string{
	"global":       "https://api.cognitive.microsofttranslator.com/translate",
	"americas":     "https://api-nam.cognitive.microsofttranslator.com/translate",
	"asia-pacific": "https://api-apc.cognitive.microsofttranslator.com/translate",
	"europe":       "https://api-eur.cognitive.microsofttranslator.com/translate",
}

const MaxUpstream = 4 << 20

var (
	keyPattern    = regexp.MustCompile(`^[!-~]{16,256}$`)
	regionPattern = regexp.MustCompile(`^[a-z0-9]{0,40}$`)
	usagePattern  = regexp.MustCompile(`^[0-9]{1,9}$`)
)

type Client struct {
	key, region, endpointID string
	client                  *http.Client
}

func New(key, region, endpointID string, transport http.RoundTripper) *Client {
	if endpointID == "" || key == "" || !ValidSettings(key, region, endpointID) {
		return nil
	}
	return &Client{key, region, endpointID, azureHTTPClient(transport)}
}

func networkFailure(err error) *protocol.Failure {
	var n net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &n) && n.Timeout() {
		return protocol.Timeout()
	}
	return protocol.Unavailable()
}

func (a *Client) Translate(ctx context.Context, b *protocol.Batch, trace string) ([]string, *int, *protocol.Failure) {
	q := url.Values{"api-version": {"3.0"}, "to": {b.Target}}
	if b.Source != "auto" {
		q.Set("from", b.Source)
	}
	texts := make([]struct{ Text string }, len(b.Lines))
	for i, s := range b.Lines {
		texts[i].Text = s
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoints[a.endpointID]+"?"+q.Encode(), bytes.NewReader(protocol.Encode(texts)))
	if err != nil {
		return nil, nil, protocol.Unavailable()
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Ocp-Apim-Subscription-Key", a.key)
	if a.region != "" && a.region != "global" {
		req.Header.Set("Ocp-Apim-Subscription-Region", a.region)
	}
	req.Header.Set("X-ClientTraceId", trace)
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, nil, networkFailure(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxUpstream+1))
	if err != nil {
		return nil, nil, networkFailure(err)
	}
	if len(data) > MaxUpstream {
		return nil, nil, protocol.UpstreamError()
	}
	if resp.StatusCode != 200 {
		return nil, nil, protocol.MapError(resp.StatusCode, data, resp.Header.Get("Retry-After"))
	}
	v, valid := protocol.Decode(data)
	rows, ok := v.([]any)
	if !valid || !ok || len(rows) != len(b.Lines) {
		return nil, nil, protocol.UpstreamError()
	}
	result := make([]string, len(rows))
	for i, row := range rows {
		obj, _ := row.(protocol.Object)
		translations, _ := obj["translations"].([]any)
		if len(translations) != 1 {
			return nil, nil, protocol.UpstreamError()
		}
		t, _ := translations[0].(protocol.Object)
		to, _ := t["to"].(string)
		text, _ := t["text"].(string)
		if !strings.EqualFold(to, b.Target) || protocol.Blank(text) || strings.ContainsAny(text, "\r\n") {
			return nil, nil, protocol.UpstreamError()
		}
		result[i] = text
	}
	var metered *int
	if s := resp.Header.Get("X-metered-usage"); usagePattern.MatchString(s) {
		n, _ := strconv.Atoi(s)
		metered = &n
	}
	return result, metered, nil
}

func (a *Client) CloseIdleConnections() { a.client.CloseIdleConnections() }

func ValidEndpoint(id string) bool { return endpoints[id] != "" }

// Partial settings are allowed while translation is paused.
func ValidSettings(key, region, endpointID string) bool {
	return (endpointID == "" || ValidEndpoint(endpointID)) && regionPattern.MatchString(region) && (key == "" || keyPattern.MatchString(key))
}
