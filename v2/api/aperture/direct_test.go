package aperture

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/goaperture/goaperture/v2/api/auth"
	"github.com/goaperture/goaperture/v2/api/client"
	"github.com/goaperture/goaperture/v2/exception"
)

type directTestInput struct {
	Name string
}

type directTestOutput struct {
	Value string
}

type directTestPayload struct {
	auth.Permissions `json:"permissions"`
}

const directTestSecret = "direct-test-secret"

func newDirectTestApi() *Api[directTestPayload] {
	privateRoute := &Route[directTestInput, directTestOutput]{
		PrivateAccess: true,
		Handler: func(ctx context.Context, input directTestInput) directTestOutput {
			return directTestOutput{Value: input.Name}
		},
	}

	publicRoute := &Route[directTestInput, directTestOutput]{
		Handler: func(ctx context.Context, input directTestInput) directTestOutput {
			return directTestOutput{Value: input.Name}
		},
	}

	return &Api[directTestPayload]{
		routes: Routes{
			"/v1/test/private": Handle(privateRoute),
			"/v1/test/public":  Handle(publicRoute),
		},
		Auth: &auth.Auth[directTestPayload]{Secret: directTestSecret},
	}
}

func directTestToken(permissions auth.Permissions) string {
	tokenAuth := &auth.Auth[directTestPayload]{
		Secret: directTestSecret,
		UserId: "test-user",
		GetPayload: func(id auth.ID) directTestPayload {
			return directTestPayload{Permissions: permissions}
		},
	}

	return tokenAuth.GetDevToken()
}

func TestDirectCallPublicRouteWithoutToken(t *testing.T) {
	api := newDirectTestApi()

	output, err := api.DirectCall(context.Background(), "/v1/test/public", directTestInput{Name: "public"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := output.(directTestOutput).Value; got != "public" {
		t.Fatalf("unexpected output: %q", got)
	}
}

func TestDirectCallPrivateRouteRequiresToken(t *testing.T) {
	api := newDirectTestApi()

	_, err := api.DirectCall(context.Background(), "/v1/test/private", directTestInput{Name: "private"})
	if err == nil {
		t.Fatal("expected access error")
	}

	var panicErr exception.CustomPanic
	if !errors.As(err, &panicErr) {
		t.Fatalf("expected CustomPanic, got %T: %v", err, err)
	}
	if panicErr.Permission != "test_private" {
		t.Fatalf("unexpected permission: %q", panicErr.Permission)
	}
}

func TestDirectCallPrivateRouteRequiresPermission(t *testing.T) {
	api := newDirectTestApi()
	ctx := client.WithToken(context.Background(), directTestToken(auth.Permissions{"other_permission"}))

	_, err := api.DirectCall(ctx, "/v1/test/private", directTestInput{Name: "private"})
	if err == nil {
		t.Fatal("expected access error")
	}

	var panicErr exception.CustomPanic
	if !errors.As(err, &panicErr) {
		t.Fatalf("expected CustomPanic, got %T: %v", err, err)
	}
	if panicErr.Code != "ACCESS_DENIED" {
		t.Fatalf("unexpected code: %q", panicErr.Code)
	}
}

func TestDirectCallPrivateRouteWithPermission(t *testing.T) {
	api := newDirectTestApi()
	ctx := client.WithToken(context.Background(), directTestToken(auth.Permissions{"test_private"}))

	output, err := api.DirectCall(ctx, "/v1/test/private", directTestInput{Name: "private"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := output.(directTestOutput).Value; got != "private" {
		t.Fatalf("unexpected output: %q", got)
	}
}

func TestDirectCallPrivateRouteRejectsInvalidToken(t *testing.T) {
	api := newDirectTestApi()
	ctx := client.WithToken(context.Background(), "invalid-token")

	_, err := api.DirectCall(ctx, "/v1/test/private", directTestInput{Name: "private"})
	if err == nil {
		t.Fatal("expected token error")
	}

	var panicErr exception.CustomPanic
	if !errors.As(err, &panicErr) {
		t.Fatalf("expected CustomPanic, got %T: %v", err, err)
	}
	if panicErr.Status.Code != 401 {
		t.Fatalf("unexpected status: %d", panicErr.Status.Code)
	}
}

func TestDirectCallResolvesRouteAliases(t *testing.T) {
	api := newDirectTestApi()
	ctx := client.WithToken(context.Background(), directTestToken(auth.Permissions{"test_private"}))

	aliases := []string{
		"/v1/test/private",
		"v1_test_private",
		"v1TestPrivate",
		"test_private",
	}

	for _, alias := range aliases {
		output, err := api.DirectCall(ctx, alias, directTestInput{Name: alias})
		if err != nil {
			t.Fatalf("alias %q: unexpected error: %v", alias, err)
		}
		if got := output.(directTestOutput).Value; got != alias {
			t.Fatalf("alias %q: unexpected output %q", alias, got)
		}
	}
}

func TestDirectCallAliasUsesCanonicalPermission(t *testing.T) {
	api := newDirectTestApi()
	ctx := client.WithToken(context.Background(), directTestToken(auth.Permissions{"other_permission"}))

	_, err := api.DirectCall(ctx, "v1_test_private", directTestInput{Name: "private"})
	if err == nil {
		t.Fatal("expected access error")
	}

	var panicErr exception.CustomPanic
	if !errors.As(err, &panicErr) {
		t.Fatalf("expected CustomPanic, got %T: %v", err, err)
	}
	if panicErr.Permission != "test_private" {
		t.Fatalf("unexpected permission: %q", panicErr.Permission)
	}
}

func TestDirectCallResolvesPrefixedPermissionKey(t *testing.T) {
	api := newDirectTestApi()
	api.AccessPrefix = "api"

	ctx := client.WithToken(context.Background(), directTestToken(auth.Permissions{"api_test_private"}))
	output, err := api.DirectCall(ctx, "api_test_private", directTestInput{Name: "private"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := output.(directTestOutput).Value; got != "private" {
		t.Fatalf("unexpected output: %q", got)
	}
}

func TestDirectCallUnknownAlias(t *testing.T) {
	api := newDirectTestApi()

	_, err := api.DirectCall(context.Background(), "v1_test_unknown", directTestInput{})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not found error, got: %v", err)
	}
}

func TestDirectCallAmbiguousAlias(t *testing.T) {
	route := func() Switch {
		return Handle(&Route[directTestInput, directTestOutput]{
			Handler: func(ctx context.Context, input directTestInput) directTestOutput {
				return directTestOutput{Value: input.Name}
			},
		})
	}

	api := &Api[directTestPayload]{
		routes: Routes{
			"/v1/a/b": route(),
			"/v1/ab":  route(),
		},
	}

	_, err := api.DirectCall(context.Background(), "v1_ab", directTestInput{})
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous error, got: %v", err)
	}
}

func TestDirectCallJSON(t *testing.T) {
	api := newDirectTestApi()

	output, err := api.DirectCallJSON(context.Background(), "v1_test_public", []byte(`{"name":"public"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := output.(directTestOutput).Value; got != "public" {
		t.Fatalf("unexpected output: %q", got)
	}

	ctx := client.WithToken(context.Background(), directTestToken(auth.Permissions{"test_private"}))
	output, err = api.DirectCallJSON(ctx, "v1_test_private", []byte(`{"name":"private"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := output.(directTestOutput).Value; got != "private" {
		t.Fatalf("unexpected output: %q", got)
	}

	if _, err := api.DirectCallJSON(context.Background(), "v1_test_public", []byte(`{bad`)); err == nil {
		t.Fatal("expected json error")
	}
}

func TestCallJSONWithoutAccessCheck(t *testing.T) {
	api := newDirectTestApi()

	output, err := api.callJSON(context.Background(), "v1_test_private", []byte(`{"name":"private"}`), false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := output.(directTestOutput).Value; got != "private" {
		t.Fatalf("unexpected output: %q", got)
	}
}
