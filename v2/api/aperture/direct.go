package aperture

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/goaperture/goaperture/v2/api/auth"
	"github.com/goaperture/goaperture/v2/api/client"
	"github.com/goaperture/goaperture/v2/exception"
)

// DirectCall вызывает handler роута напрямую, без HTTP-слоя.
// Для приватных роутов проверяет токен и permissions так же, как HTTP-handler:
// токен берётся из ctx (client.WithToken), accessKey — из path и AccessPrefix.
// Роут можно указать путём ("/v1/hello/private-world"), snake-алиасом
// ("v1_hello_private_world") или camel-алиасом ("v1HelloPrivateWorld").
func (a *Api[P]) DirectCall(ctx context.Context, path string, input any) (any, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	routePath, route, err := a.findRoute(path)
	if err != nil {
		return nil, err
	}
	if route.DirectCall == nil {
		return nil, fmt.Errorf("aperture: route %q is not directly callable", routePath)
	}

	if route.PrivateAccess {
		if err := a.checkDirectAccess(ctx, routePath); err != nil {
			return nil, err
		}
	}

	return route.DirectCall(ctx, input)
}

// DirectCallJSON — как DirectCall, но input декодируется из JSON в тип I.
func (a *Api[P]) DirectCallJSON(ctx context.Context, path string, input []byte) (any, error) {
	return a.callJSON(ctx, path, input, true)
}

// callJSON — общий вызов JSON-handler'а. checkAccess=false используется
// плагинами, которые сами проверяют доступ (например, codemode по key).
func (a *Api[P]) callJSON(ctx context.Context, path string, input []byte, checkAccess bool) (any, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	routePath, route, err := a.findRoute(path)
	if err != nil {
		return nil, err
	}
	if route.DirectCallJSON == nil {
		return nil, fmt.Errorf("aperture: route %q is not directly callable", routePath)
	}

	if checkAccess && route.PrivateAccess {
		if err := a.checkDirectAccess(ctx, routePath); err != nil {
			return nil, err
		}
	}

	return route.DirectCallJSON(ctx, input)
}

// findRoute находит роут по точному пути или по нормализованному алиасу:
// пути, permission-ключу (с учётом AccessPrefix), snake/camel варианту.
func (a *Api[P]) findRoute(identifier string) (string, Switch, error) {
	if route, ok := a.routes[identifier]; ok {
		return identifier, route, nil
	}

	key := normalizeRouteKey(identifier)
	if key == "" {
		return "", Switch{}, fmt.Errorf("aperture: route %q not found", identifier)
	}

	var matchedPath string
	var matchedRoute Switch
	found := false

	for path, route := range a.routes {
		if normalizeRouteKey(path) != key &&
			normalizeRouteKey(auth.GetAccessKeyFromUrl(path, a.AccessPrefix)) != key {
			continue
		}

		if found {
			return "", Switch{}, fmt.Errorf("aperture: route %q is ambiguous (matches %q and %q)", identifier, matchedPath, path)
		}

		found = true
		matchedPath = path
		matchedRoute = route
	}

	if !found {
		return "", Switch{}, fmt.Errorf("aperture: route %q not found", identifier)
	}

	return matchedPath, matchedRoute, nil
}

// normalizeRouteKey оставляет только буквы/цифры в нижнем регистре:
// "/v1/hello/private-world", "v1_hello_private_world" и "v1HelloPrivateWorld"
// дают один и тот же ключ "v1helloprivateworld".
func normalizeRouteKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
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
