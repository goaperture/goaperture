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

	"github.com/goaperture/goaperture/v2/api/aperture"
)

// DefaultPath — путь JSON-схемы по умолчанию.
const DefaultPath = "/swagger/doc.json"

// Config — настройка плагина.
type Config struct {
	Title       string // заголовок API, по умолчанию "Aperture API"
	Description string // описание API
	Version     string // версия API, по умолчанию "1.0.0"
	Path        string // путь JSON-схемы, по умолчанию "/swagger/doc.json"
	Server      string // overrides servers[0].url, по умолчанию http://localhost:<port>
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

// Bind регистрирует handler схемы на mux сервера.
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
}
