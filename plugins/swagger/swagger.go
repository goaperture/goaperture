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

	// CSS Swagger UI (в bundle JS стилей нет)
	cssURL := ""
	if p.ui() == UISwagger {
		cssURL = uiPath + "/swagger-ui.css"
		ctx.HandleFunc(http.MethodGet+" "+cssURL, assetHandler("swagger-ui.css"))
	}

	// спека строится один раз при старте — валидируем $ref до регистрации
	sanitizeRefs(spec)

	ctx.HandleFunc(http.MethodGet+" "+uiPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(p.uiHTML(path, jsURL, cssURL)))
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

// sanitizeRefs удаляет $ref на несуществующие components/schemas —
// ReDoc на таких ссылках падает (reading '$ref'). Схемы tstree могут
// ссылаться на имена пустых корней (Declare без заполнения).
func sanitizeRefs(spec *OpenAPI) {
	schemas := spec.Components.Schemas

	var walk func(s *Schema)
	walk = func(s *Schema) {
		if s == nil {
			return
		}
		if s.Ref != "" && !existsSchema(schemas, s.Ref) {
			*s = Schema{} // $ref -> any
		}
		for _, sub := range s.OneOf {
			walk(sub)
		}
		for _, sub := range s.AnyOf {
			walk(sub)
		}
		for _, sub := range s.AllOf {
			walk(sub)
		}
		if s.Items != nil {
			walk(s.Items)
		}
		if s.AdditionalProperties != nil {
			walk(s.AdditionalProperties)
		}
		for _, prop := range s.Properties {
			walk(prop)
		}
	}

	for _, s := range schemas {
		walk(s)
	}
	for _, item := range spec.Paths {
		for _, op := range []*Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete} {
			if op == nil {
				continue
			}
			for _, param := range op.Parameters {
				walk(param.Schema)
			}
			if op.RequestBody != nil {
				for _, c := range op.RequestBody.Content {
					walk(c.Schema)
				}
			}
			for _, resp := range op.Responses {
				if resp == nil {
					continue
				}
				for _, c := range resp.Content {
					walk(c.Schema)
				}
			}
		}
	}
}

// existsSchema — есть ли схема с таким именем (#/components/schemas/X).
func existsSchema(schemas map[string]*Schema, ref string) bool {
	const prefix = "#/components/schemas/"
	if !strings.HasPrefix(ref, prefix) {
		return false
	}
	_, ok := schemas[strings.TrimPrefix(ref, prefix)]
	return ok
}
