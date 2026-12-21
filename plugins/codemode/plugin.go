// Package codemode — плагин для выполнения JS-кода с доступом к роутам aperture.
//
// Подключение:
//
//	server.Plugin(codemode.Init(func(key string) auth.Permissions {
//	    return auth.Permissions{"read-all"}
//	})).Run()
//
// GET  /codemode/{key}          — описание доступных функций
// POST /codemode/{key}/execute  — выполнение JS-кода (code в теле запроса)
package codemode

import (
	"net/http"
	"strings"
	"time"

	"github.com/goaperture/goaperture/v2/api/aperture"
	"github.com/goaperture/goaperture/v2/api/auth"
)

const (
	// DefaultPath — базовый путь плагина.
	DefaultPath = "/codemode"
	// DefaultTimeout — лимит выполнения JS-кода.
	DefaultTimeout = 5 * time.Second
	// MaxCodeSize — максимальный размер code в байтах.
	MaxCodeSize = 256 * 1024
)

// Config — настройка плагина.
type Config struct {
	// Key возвращает permissions по ключу. Может паниковать через
	// exception.Fall, если ключ неизвестен.
	Key func(key string) auth.Permissions
	// Path — базовый путь, по умолчанию "/codemode".
	Path string
	// Timeout — лимит выполнения JS, по умолчанию 5 секунд.
	Timeout time.Duration
}

// Plugin — реализация aperture.Plugin.
type Plugin struct {
	cfg Config

	ctx      aperture.PluginContext
	doc      aperture.DocResult
	routes   map[string]aperture.DocOutput
	routeErr error

	base string
}

// Init создаёт плагин с callback'ом для разрешения ключа в permissions.
func Init(key func(string) auth.Permissions) *Plugin {
	return New(Config{Key: key})
}

// New создаёт плагин codemode.
func New(cfg Config) *Plugin {
	return &Plugin{cfg: cfg}
}

func (p *Plugin) Name() string {
	return "codemode"
}

// Bind собирает документацию и регистрирует endpoint'ы плагина.
func (p *Plugin) Bind(ctx aperture.PluginContext) {
	p.ctx = ctx
	p.doc = ctx.Doc()

	base := p.cfg.Path
	if base == "" {
		base = DefaultPath
	}
	if !strings.HasPrefix(base, "/") {
		base = "/" + base
	}
	base = strings.TrimSuffix(base, "/")

	p.base = base
	p.routes = make(map[string]aperture.DocOutput, len(p.doc.Schema))

	for _, out := range p.doc.Schema {
		if out.Type != "rest" {
			continue
		}

		name := jsName(out.Url)
		if existing, ok := p.routes[name]; ok {
			if p.routeErr == nil {
				p.routeErr = &routeCollisionError{
					name: name,
					a:    existing.Url,
					b:    out.Url,
				}
			}
			continue
		}

		p.routes[name] = out
	}

	ctx.HandleFunc(http.MethodGet+" "+base+"/{key}", p.handleDocs)
	ctx.HandleFunc(http.MethodPost+" "+base+"/{key}/execute", p.handleExecute)
}

func (p *Plugin) timeout() time.Duration {
	if p.cfg.Timeout > 0 {
		return p.cfg.Timeout
	}
	return DefaultTimeout
}

func (p *Plugin) permissions(key string) auth.Permissions {
	if p.cfg.Key == nil {
		return nil
	}
	return p.cfg.Key(key)
}

type routeCollisionError struct {
	name string
	a    string
	b    string
}

func (e *routeCollisionError) Error() string {
	return "codemode: route name collision: " + e.name + " (" + e.a + " and " + e.b + ")"
}
