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
//
// Роуты из DefaultExclude (выдача/отзыв/обновление Access Token) в codemode
// не попадают: их нельзя вызывать из JS.
package codemode

import (
	"net/http"
	"strings"
	"time"

	"github.com/goaperture/goaperture/v2/api/aperture"
	"github.com/goaperture/goaperture/v2/api/auth"
	"github.com/goaperture/goaperture/v2/api/auth/auth_paths"
)

const (
	// DefaultPath — базовый путь плагина.
	DefaultPath = "/codemode"
	// DefaultTimeout — лимит выполнения JS-кода.
	DefaultTimeout = 5 * time.Second
	// MaxCodeSize — максимальный размер code в байтах.
	MaxCodeSize = 256 * 1024
)

// DefaultExclude — пути роутов, которые запрещено вызывать из codemode.
// Это эндпоинты авторизации: они выдают, блокируют и обновляют Access Token.
var DefaultExclude = []string{
	auth_paths.LOGIN,
	auth_paths.LOGOUT,
	auth_paths.REFRESH,
}

// Config — настройка плагина.
type Config struct {
	// Key возвращает permissions по ключу. Может паниковать через
	// exception.Fall, если ключ неизвестен.
	Key func(key string) auth.Permissions
	// Exclude — дополнительные пути роутов, исключённые из codemode.
	// Применяются вместе с DefaultExclude.
	Exclude []string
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

	excluded := p.excludePaths(ctx.Prefix())
	for _, out := range p.doc.Schema {
		if out.Type != "rest" {
			continue
		}
		if _, skip := excluded[normalizeRoutePath(out.Url)]; skip {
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

// excludePaths — множество путей, которые не попадут в codemode.
// Помимо DefaultExclude и Config.Exclude учитывается префикс сервера:
// "/v1/auth/login" и "/api/v1/auth/login" считаются одним роутом.
func (p *Plugin) excludePaths(prefix string) map[string]struct{} {
	paths := make(map[string]struct{}, len(DefaultExclude)+len(p.cfg.Exclude))
	prefix = normalizeRoutePath(prefix)
	if prefix == "/" {
		prefix = ""
	}

	for _, list := range [][]string{DefaultExclude, p.cfg.Exclude} {
		for _, path := range list {
			path = normalizeRoutePath(path)
			if path == "" || path == "/" {
				continue
			}

			paths[path] = struct{}{}
			if prefix != "" && !strings.HasPrefix(path, prefix+"/") {
				paths[prefix+path] = struct{}{}
			}
		}
	}

	return paths
}

func normalizeRoutePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if len(path) > 1 {
		path = strings.TrimSuffix(path, "/")
	}
	return path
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
