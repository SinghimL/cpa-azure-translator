package translator

import (
	"net/http"
	"time"
)

// Translation and language lookup share the same direct HTTPS policy.
func azureHTTPClient(transport http.RoundTripper) *http.Client {
	if transport == nil {
		protocols := new(http.Protocols)
		protocols.SetHTTP1(true)
		transport = &http.Transport{
			Protocols:           protocols,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     20 * time.Second,
			DisableCompression:  true,
			TLSHandshakeTimeout: 6 * time.Second,
		}
	}
	return &http.Client{
		Transport: transport,
		Timeout:   6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
