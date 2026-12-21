package aperture

import (
	"context"
	"fmt"
	"net/http"

	"github.com/goaperture/goaperture/v2/api/auth"
	"github.com/goaperture/goaperture/v2/api/client"
	"github.com/goaperture/goaperture/v2/exception"
)

// DirectCall вызывает handler роута напрямую, без HTTP-слоя.
// Для приватных роутов проверяет токен и permissions так же, как HTTP-handler:
// токен берётся из ctx (client.WithToken), accessKey — из path и AccessPrefix.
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

	if route.PrivateAccess {
		if err := a.checkDirectAccess(ctx, path); err != nil {
			return nil, err
		}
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

// checkDirectAccess повторяет проверку из mainHandler:
// accessKey из URL, JWT из контекста, permission из auth.TempPayload.
func (a *Api[P]) checkDirectAccess(ctx context.Context, path string) (err error) {
	accessKey := auth.GetAccessKeyFromUrl(path, a.AccessPrefix)

	if a.Auth == nil {
		return fmt.Errorf("aperture: route %q requires auth, but auth is not configured", path)
	}

	token := client.GetToken(ctx)
	if token == nil || *token == "" {
		return accessDenied(accessKey)
	}

	// GetPayloadFromJwt паникует exception.CustomPanic на битом/просроченном токене.
	defer func() {
		if r := recover(); r != nil {
			if v, ok := r.(exception.CustomPanic); ok {
				err = v
				return
			}
			panic(r)
		}
	}()

	payload := auth.GetPayloadFromJwt[auth.TempPayload](*token, a.Auth.GetSecret())
	if payload == nil || !payload.Permissions.Check(accessKey) {
		return accessDenied(accessKey)
	}

	return nil
}

// accessDenied — тот же ответ, что exception.NotAccess в HTTP.
func accessDenied(permission string) exception.CustomPanic {
	return exception.CustomPanic{
		Message:    "Нет доступа",
		Code:       "ACCESS_DENIED",
		Permission: permission,
		Status: exception.Status{
			Code: http.StatusForbidden,
			Text: http.StatusText(http.StatusForbidden),
		},
	}
}
