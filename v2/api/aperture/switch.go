package aperture

import (
	"context"
	"fmt"

	"github.com/goaperture/goaperture/v2/api/collector"
	"github.com/goaperture/goaperture/v2/api/tstree"
)

type Switch struct {
	Handler           ConfigHandler
	DirectCall        func(ctx context.Context, input any) (any, error)
	PrepareCall       func(token string, reg *tstree.Registry, types Types) collector.RouteDump
	PrivateAccess     bool
	AccessDescription string
	// Description — описание эндпоинта.
	// Укажите целевое действие в инфинитиве (например: получить..., создать..., обновить...).
	Description string
	Method      string
	Types       Types
}

// DirectCall вызывает handler роута напрямую, без HTTP-слоя.
func (a *Api[P]) DirectCall(ctx context.Context, path string, input any) (any, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	route, ok := a.routes[path]
	if !ok {
		return nil, fmt.Errorf("aperture: route %q not found", path)
	}
	if route.DirectCall == nil {
		return nil, fmt.Errorf("aperture: route %q is not directly callable", path)
	}

	return route.DirectCall(ctx, input)
}

// DirectCallX — DirectCall с паникой при ошибке.
func (a *Api[P]) DirectCallX(ctx context.Context, path string, input any) any {
	output, err := a.DirectCall(ctx, path, input)
	if err != nil {
		panic(err)
	}
	return output
}
