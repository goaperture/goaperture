// Package swagger — плагин OpenAPI для сервера aperture.
//
// Подключение:
//
//	server.Plugin(swagger.New(swagger.Config{
//	    Title:   "My API",
//	    Version: "1.0.0",
//	})).Run()
//
// После Run() JSON-схема доступна на GET /swagger/doc.json.
// Схема строится из doc-дерева сервера (tstree): Named-типы ложатся в
// components/schemas, роуты — в paths. WebSocket-роуты не описываются.
package swagger

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/goaperture/goaperture/v2/api/aperture"
)

// DefaultPath — путь JSON-схемы по умолчанию.
const DefaultPath = "/swagger/doc.json"

// DefaultUIPath — путь HTML-страницы UI по умолчанию.
const DefaultUIPath = "/swagger"

// ui — движок UI (пустая строка = Swagger UI).
func (p *Plugin) ui() string {
	if p.cfg.UI == "" {
		return UISwagger
	}
	return p.cfg.UI
}

// Config — настройка плагина.
type Config struct {
	Title       string // заголовок API, по умолчанию "Aperture API"
	Description string // описание API
	Version     string // версия API, по умолчанию "1.0.0"
	Path        string // путь JSON-схемы, по умолчанию "/swagger/doc.json"
	Server      string // overrides servers[0].url, по умолчанию http://localhost:<port>
	UI          string // движок UI: UISwagger (default) | UIScalar | UIReDoc | UINone
}

// Plugin — реализация aperture.Plugin.
type Plugin struct {
	cfg Config
}

// New создаёт плагин swagger.
func New(cfg Config) *Plugin {
	return &Plugin{cfg: cfg}
}

func (p *Plugin) Name() string {
	return "swagger"
}

// Bind регистрирует handler'ы: JSON-схему и HTML-страницу UI.
func (p *Plugin) Bind(ctx aperture.PluginContext) {
	spec := p.Build(ctx.Doc(), ctx.Port())

	path := p.cfg.Path
	if path == "" {
		path = DefaultPath
	}

	ctx.HandleFunc(http.MethodGet+" "+path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(spec)
	})

	if p.ui() == UINone {
		return
	}

	// HTML-страница: по умолчанию /swagger (родитель пути JSON)
	uiPath := DefaultUIPath
	if path != DefaultPath {
		uiPath = strings.TrimSuffix(path, "/doc.json")
	}
	if uiPath == path { // Path задан без /doc.json на конце — UI некуда вешать
		return
	}

	// JS движка: /swagger/<файл> — сосед с HTML-страницей
	jsURL := uiPath + "/" + p.assetName()
	ctx.HandleFunc(http.MethodGet+" "+jsURL, assetHandler(p.assetName()))

	ctx.HandleFunc(http.MethodGet+" "+uiPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(p.uiHTML(path, jsURL)))
	})
}

// assetName — имя JS-файла выбранного движка.
func (p *Plugin) assetName() string {
	switch p.ui() {
	case UIScalar:
		return "scalar.min.js"
	case UIReDoc:
		return "redoc.standalone.js"
	default:
		return "swagger-ui-bundle.js"
	}
}
