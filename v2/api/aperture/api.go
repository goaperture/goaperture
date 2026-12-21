package aperture

import (
	"fmt"
	"net/http"

	"github.com/goaperture/goaperture/v2/api/auth"
	"github.com/goaperture/goaperture/v2/metrics"
	ws "github.com/goaperture/goaperture/v2/ws/aperture"
)

type Payload any

type Api[P Payload] struct {
	Port         int
	Prefix       string
	routes       Routes
	Token        string
	AccessPrefix string
	ws           *ws.WebSockets
	Auth         *auth.Auth[P]
	middleware   *func(next http.Handler) http.Handler
	Metrics      bool
	plugins      []Plugin
}

// Plugin подключает плагин к серверу. Вызывать до Run().
func (a *Api[P]) Plugin(p Plugin) *Api[P] {
	a.plugins = append(a.plugins, p)
	return a
}

func (a *Api[P]) Run() error {
	server := http.NewServeMux()
	var secret = auth.XSecret{}

	if a.Auth != nil {
		secret = a.Auth.GetSecret()
	}

	for path, route := range a.routes {
		server.HandleFunc(path, route.Handler(secret, a.AccessPrefix))
	}

	if a.Auth != nil {
		a.Auth.SetPrefix(a.Prefix)
		a.Auth.BindHanders(server)
	}

	if a.ws != nil {
		a.ws.BindHanders(server, secret, a.AccessPrefix)
	}

	if a.Metrics {
		metrics.BindHanders(server)
	}

	if a.Token != "" {
		server.HandleFunc(DOC_URL, docHandle(a))
	}

	// плагины: до ListenAndServe — регистрируют handlers и забирают схему
	if len(a.plugins) > 0 {
		ctx := &pluginContext[P]{api: a, mux: server}
		for _, p := range a.plugins {
			fmt.Printf("PLUGIN: %s\n", p.Name())
			p.Bind(ctx)
		}
	}

	return http.ListenAndServe(fmt.Sprintf(":%d", a.Port), a.wrap(server))
}

func (a *Api[P]) wrap(server *http.ServeMux) http.Handler {
	if a.middleware != nil {
		return (*a.middleware)(server)
	}

	return server
}
