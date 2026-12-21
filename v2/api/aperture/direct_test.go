package aperture

import (
	"context"
	"errors"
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
