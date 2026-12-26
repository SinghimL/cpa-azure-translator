package management

import (
	_ "embed"
	"encoding/base64"
	"strings"

	"github.com/SinghimL/cpa-azure-translator/internal/protocol"
	"github.com/SinghimL/cpa-azure-translator/internal/translator"
	"github.com/SinghimL/cpa-azure-translator/internal/version"
)

//go:embed web/logo.svg
var logoSVG []byte

// The installed plugin must work without access to the release repository.
var LogoURI = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(logoSVG)

//go:embed web/index.html
var pageTemplate string

//go:embed web/style.css
var style string

//go:embed web/app.js
var script string

//go:embed web/languages.json
var snapshot []byte

var Bundled = translator.ParseCatalog(snapshot)

// Only build-time public data may appear on the unauthenticated resource.
// Marshal with HTML escaping so labels cannot terminate the JSON script.
var Page = []byte(strings.NewReplacer(
	"__STYLE__", strings.TrimSuffix(style, "\n"),
	"__SCRIPT__", strings.TrimSuffix(script, "\n"),
	"__PLUGIN_VERSION__", version.Version,
	"__PLUGIN_LOGO__", LogoURI,
	"__PUBLIC_LANGUAGES__", string(protocol.Encode(Bundled)),
).Replace(pageTemplate))
