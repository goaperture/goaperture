package aperture

import (
	"context"

	"github.com/goaperture/goaperture/v2/api/collector"
	"github.com/goaperture/goaperture/v2/api/tstree"
)

type Switch struct {
	Handler           ConfigHandler
	DirectCall        func(ctx context.Context, input any) (any, error)
	DirectCallJSON    func(ctx context.Context, input []byte) (any, error)
	PrepareCall       func(token string, reg *tstree.Registry, types Types) collector.RouteDump
	PrivateAccess     bool
	AccessDescription string
	// Description — описание эндпоинта.
	// Укажите целевое действие в инфинитиве (например: получить..., создать..., обновить...).
	Description string
	Method      string
	Types       Types
}
