package aperture

import (
	"context"
	"encoding/json"
	"net/http"
)

// Plugin — подключаемый модуль сервера (swagger, codemode, ...).
type Plugin interface {
	// Name — имя плагина (для логов и конфликтов).
	Name() string
	// Bind вызывается сервером один раз перед ListenAndServe.
	Bind(ctx PluginContext)
}

// PluginContext — то, что сервер даёт плагину.
type PluginContext interface {
	// Doc — doc-схема роутов (версия 3, с tstree-деревьями).
	Doc() DocResult
	// HandleFunc регистрирует handler плагина на mux сервера
	// (паттерн с методом: "GET /swagger/doc.json").
	HandleFunc(pattern string, handler http.HandlerFunc)
	// CallJSON вызывает handler роута без HTTP-auth.
	// Плагин сам отвечает за проверку доступа.
	CallJSON(ctx context.Context, path string, input []byte) (any, error)
	// Port — порт сервера.
	Port() int
	// Prefix — префикс роутов.
	Prefix() string
}

// pluginContext — реализация PluginContext, выдаётся сервером плагинам в Bind.
type pluginContext[P Payload] struct {
	api *Api[P]
	mux *http.ServeMux
}

func (c *pluginContext[P]) Doc() DocResult {
	return c.api.CollectDocsV3()
}

func (c *pluginContext[P]) HandleFunc(pattern string, handler http.HandlerFunc) {
	c.mux.HandleFunc(pattern, handler)
}

func (c *pluginContext[P]) CallJSON(ctx context.Context, path string, input []byte) (any, error) {
	return c.api.callJSON(ctx, path, input, false)
}

func (c *pluginContext[P]) Port() int {
	return c.api.Port
}

func (c *pluginContext[P]) Prefix() string {
	return c.api.Prefix
}

// encodeDoc — общий helper: отдаёт схему как JSON (используется docHandle и плагинами).
func encodeDoc(w http.ResponseWriter, result any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
