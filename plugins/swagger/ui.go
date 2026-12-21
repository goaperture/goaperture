package swagger

import (
	"strings"
)

// Движки UI (Config.UI):
//   - UISwagger — классический Swagger UI (default)
//   - UIScalar  — Scalar API Reference
//   - UIReDoc   — ReDoc
//   - UINone    — без HTML, только JSON
//
// JS всех движков зашит в бинарник (embed) и раздаётся рядом со страницей
// — работает офлайн, без CDN.
const (
	UISwagger = "swagger"
	UIScalar  = "scalar"
	UIReDoc   = "redoc"
	UINone    = "none"
)

// uiHTML — HTML-страница UI. specURL — путь JSON-схемы, jsURL — путь зашитого JS,
// cssURL — путь CSS (только Swagger UI).
func (p *Plugin) uiHTML(specURL, jsURL, cssURL string) string {
	title := p.cfg.Title
	if title == "" {
		title = "Aperture API"
	}

	t, u := escapeHTML(title), escapeHTML(specURL)
	s := escapeHTML(jsURL)
	css := escapeHTML(cssURL)

	switch p.ui() {
	case UIScalar:
		// scalar.min.js сам инициализируется от <script id="api-reference">
		return fmtHTML(t, `<script id="api-reference" data-url="`+u+`"></script>
<script src="`+s+`"></script>`)

	case UIReDoc:
		return fmtHTML(t, `<redoc spec-url="`+u+`"></redoc>
<script src="`+s+`"></script>`)

	default: // UISwagger
		return fmtHTML(t, `<link rel="stylesheet" href="`+css+`">
<div id="swagger-ui"></div>
<script src="`+s+`"></script>
<script>
  window.addEventListener('load', function () {
    window.ui = SwaggerUIBundle({
      url: '`+u+`',
      dom_id: '#swagger-ui',
      deepLinking: true,
      persistAuthorization: true
    });
  });
</script>`)
	}
}

// fmtHTML — общая обёртка страницы.
func fmtHTML(title, body string) string {
	return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>` + title + `</title>
  <style>body { margin: 0; }</style>
</head>
<body>
` + body + `
</body>
</html>`
}

// escapeHTML — значения из Config попадают в HTML-атрибуты.
var escapeHTML = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&#34;",
	"'", "&#39;",
).Replace
