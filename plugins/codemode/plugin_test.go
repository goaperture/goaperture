package codemode

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/goaperture/goaperture/v2/api/aperture"
	"github.com/goaperture/goaperture/v2/api/auth"
	"github.com/goaperture/goaperture/v2/api/auth/auth_paths"
	"github.com/goaperture/goaperture/v2/api/tstree"
	"github.com/goaperture/goaperture/v2/exception"
)

type fakeContext struct {
	doc      aperture.DocResult
	handlers map[string]http.HandlerFunc
	call     func(ctx context.Context, path string, input []byte) (any, error)
	prefix   string
}

func (f *fakeContext) Doc() aperture.DocResult {
	return f.doc
}

func (f *fakeContext) HandleFunc(pattern string, handler http.HandlerFunc) {
	f.handlers[pattern] = handler
}

func (f *fakeContext) CallJSON(ctx context.Context, path string, input []byte) (any, error) {
	return f.call(ctx, path, input)
}

func (f *fakeContext) Port() int      { return 0 }
func (f *fakeContext) Prefix() string { return f.prefix }

type testAPIResponse struct {
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Message string `json:"message"`
		Code    string `json:"code"`
		Status  struct {
			Code int `json:"code"`
		} `json:"status"`
	} `json:"error"`
}

func newFakeContext() *fakeContext {
	object := tstree.Node{
		Kind: tstree.KindObject,
		Props: map[string]tstree.Node{
			"name": {Kind: tstree.KindPrimitive, Type: "string"},
		},
	}

	return &fakeContext{
		doc: aperture.DocResult{
			Schema: []aperture.DocOutput{
				{
					Url:         "/v1/test/public",
					Type:        "rest",
					Method:      "query",
					Description: "Public route",
					Types:       aperture.Types{Input: "PublicInput", Output: "PublicOutput"},
					TS:          &tstree.Result{Input: object, Output: object},
				},
				{
					Url:         "/v1/test/private",
					Type:        "rest",
					Method:      "POST",
					Description: "Private route",
					AccessKey:   "test_private",
					Types:       aperture.Types{Input: "PrivateInput", Output: "PrivateOutput"},
					TS:          &tstree.Result{Input: object, Output: object},
				},
			},
			Version: 3,
			Named: []tstree.Named{
				{Name: "PublicInput", Node: &object},
			},
		},
		handlers: map[string]http.HandlerFunc{},
		call: func(ctx context.Context, path string, input []byte) (any, error) {
			var decoded map[string]any
			if len(input) > 0 {
				if err := json.Unmarshal(input, &decoded); err != nil {
					return nil, err
				}
			}
			return map[string]any{
				"path":   path,
				"name":   decoded["name"],
				"called": true,
			}, nil
		},
	}
}

func bindTestPlugin(t *testing.T, key func(string) auth.Permissions, timeout time.Duration) (*Plugin, *fakeContext) {
	t.Helper()

	fake := newFakeContext()
	plugin := New(Config{Key: key, Timeout: timeout})
	plugin.Bind(fake)
	return plugin, fake
}

func keyResolver(key string) auth.Permissions {
	switch key {
	case "public":
		return nil
	case "private":
		return auth.Permissions{"test_private"}
	default:
		exception.Fall("unknown key", "INVALID_KEY", http.StatusUnauthorized)
		return nil
	}
}

func doRequest(t *testing.T, fake *fakeContext, method, target string, body []byte, contentType string) (*httptest.ResponseRecorder, testAPIResponse) {
	t.Helper()

	mux := http.NewServeMux()
	for pattern, handler := range fake.handlers {
		mux.HandleFunc(pattern, handler)
	}

	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	var resp testAPIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid response json: %v\nbody: %s", err, rec.Body.String())
	}
	return rec, resp
}

func execute(t *testing.T, fake *fakeContext, key, code string) (*httptest.ResponseRecorder, testAPIResponse) {
	t.Helper()

	return doRequest(t, fake, http.MethodPost, "/codemode/"+key+"/execute", []byte(code), "text/plain")
}

func TestDocsFiltersByPermissions(t *testing.T) {
	_, fake := bindTestPlugin(t, keyResolver, time.Second)

	rec, resp := doRequest(t, fake, http.MethodGet, "/codemode/public", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", rec.Code)
	}

	var docs Docs
	if err := json.Unmarshal(resp.Data, &docs); err != nil {
		t.Fatal(err)
	}
	if len(docs.Functions) != 1 || docs.Functions[0].Name != "v1_test_public" {
		t.Fatalf("unexpected public functions: %+v", docs.Functions)
	}
	if docs.Execute.Path != "/codemode/public/execute" {
		t.Fatalf("unexpected execute path: %q", docs.Execute.Path)
	}
	if !docs.Execute.Sync || !strings.Contains(docs.Execute.Description, "await") {
		t.Fatalf("execute doc must explain synchronous calls: %+v", docs.Execute)
	}

	_, resp = doRequest(t, fake, http.MethodGet, "/codemode/private", nil, "")
	if err := json.Unmarshal(resp.Data, &docs); err != nil {
		t.Fatal(err)
	}
	if len(docs.Functions) != 2 {
		t.Fatalf("expected 2 functions, got %d", len(docs.Functions))
	}
	if docs.Functions[0].Name != "v1_test_private" || docs.Functions[1].Name != "v1_test_public" {
		t.Fatalf("unexpected private functions: %+v", docs.Functions)
	}
	if docs.Execute.Path != "/codemode/private/execute" {
		t.Fatalf("unexpected execute path: %q", docs.Execute.Path)
	}
}

func TestDocsRequiresValidKey(t *testing.T) {
	_, fake := bindTestPlugin(t, keyResolver, time.Second)

	rec, resp := doRequest(t, fake, http.MethodGet, "/codemode/bad", nil, "")
	if rec.Code != http.StatusUnauthorized || resp.Error == nil || resp.Error.Code != "INVALID_KEY" {
		t.Fatalf("expected INVALID_KEY, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestExecuteLog(t *testing.T) {
	_, fake := bindTestPlugin(t, keyResolver, time.Second)

	rec, resp := execute(t, fake, "public", `log("hello"); log([123]); log({a: 1})`)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d: %s", rec.Code, rec.Body.String())
	}

	var logs []string
	if err := json.Unmarshal(resp.Data, &logs); err != nil {
		t.Fatal(err)
	}
	want := []string{`"hello"`, `[123]`, `{"a":1}`}
	if len(logs) != len(want) {
		t.Fatalf("unexpected logs: %v", logs)
	}
	for i := range want {
		if logs[i] != want[i] {
			t.Fatalf("log %d: got %q want %q", i, logs[i], want[i])
		}
	}
}

func TestExecuteCallsPublicRoute(t *testing.T) {
	_, fake := bindTestPlugin(t, keyResolver, time.Second)

	rec, resp := execute(t, fake, "public", `log(v1_test_public({name: "igor"}))`)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d: %s", rec.Code, rec.Body.String())
	}

	var logs []string
	if err := json.Unmarshal(resp.Data, &logs); err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 {
		t.Fatalf("unexpected logs: %v", logs)
	}
	if logs[0] != `{"called":true,"name":"igor","path":"/v1/test/public"}` {
		t.Fatalf("unexpected route result: %s", logs[0])
	}
}

func TestExecutePrivateRouteRequiresPermission(t *testing.T) {
	_, fake := bindTestPlugin(t, keyResolver, time.Second)

	rec, resp := execute(t, fake, "public", `v1_test_private()`)
	if rec.Code != http.StatusBadRequest || resp.Error == nil {
		t.Fatalf("expected error, got %d: %s", rec.Code, rec.Body.String())
	}

	rec, resp = execute(t, fake, "private", `log(v1_test_private({name: "private"}))`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected success, got %d: %s", rec.Code, rec.Body.String())
	}

	var logs []string
	if err := json.Unmarshal(resp.Data, &logs); err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0] != `{"called":true,"name":"private","path":"/v1/test/private"}` {
		t.Fatalf("unexpected logs: %v", logs)
	}
}

func TestExecuteRouteErrorBecomesJsError(t *testing.T) {
	fake := newFakeContext()
	fake.call = func(ctx context.Context, path string, input []byte) (any, error) {
		return nil, exception.CustomPanic{
			Message: "route failed",
			Code:    "ROUTE_ERROR",
			Status:  exception.Status{Code: 400, Text: "Bad Request"},
		}
	}

	plugin := New(Config{Key: keyResolver, Timeout: time.Second})
	plugin.Bind(fake)

	rec, resp := execute(t, fake, "public", `try { v1_test_public(); } catch (e) { log(e.message); }`)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d: %s", rec.Code, rec.Body.String())
	}

	var logs []string
	if err := json.Unmarshal(resp.Data, &logs); err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0] != `"route failed (ROUTE_ERROR)"` {
		t.Fatalf("unexpected logs: %v", logs)
	}
}

func TestExecuteTimeout(t *testing.T) {
	_, fake := bindTestPlugin(t, keyResolver, 20*time.Millisecond)

	rec, resp := execute(t, fake, "public", `while (true) {}`)
	if rec.Code != http.StatusBadRequest || resp.Error == nil {
		t.Fatalf("expected timeout error, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestExecuteTopLevelAwait(t *testing.T) {
	_, fake := bindTestPlugin(t, keyResolver, time.Second)

	rec, resp := execute(t, fake, "public", `log(await v1_test_public({name: "igor"}))`)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d: %s", rec.Code, rec.Body.String())
	}

	var logs []string
	if err := json.Unmarshal(resp.Data, &logs); err != nil {
		t.Fatal(err)
	}
	want := `{"called":true,"name":"igor","path":"/v1/test/public"}`
	if len(logs) != 1 || logs[0] != want {
		t.Fatalf("unexpected logs: %v", logs)
	}
}

func TestExecuteAsyncRejection(t *testing.T) {
	_, fake := bindTestPlugin(t, keyResolver, time.Second)

	rec, resp := execute(t, fake, "public", `(async () => { throw new Error("boom") })()`)
	if rec.Code != http.StatusBadRequest || resp.Error == nil || !strings.Contains(resp.Error.Message, "boom") {
		t.Fatalf("expected async error, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRouteCollision(t *testing.T) {
	fake := newFakeContext()
	fake.doc.Schema = []aperture.DocOutput{
		{Url: "/v1/a-b", Type: "rest"},
		{Url: "/v1/a/b", Type: "rest"},
	}

	Init(keyResolver).Bind(fake)

	rec, resp := doRequest(t, fake, http.MethodGet, "/codemode/public", nil, "")
	if rec.Code != http.StatusInternalServerError || resp.Error == nil || resp.Error.Code != "CODEMODE_CONFIG" {
		t.Fatalf("expected 500 collision error, got %d: %s", rec.Code, rec.Body.String())
	}

	rec, resp = doRequest(t, fake, http.MethodPost, "/codemode/public/execute", []byte(`log("test")`), "text/plain")
	if rec.Code != http.StatusInternalServerError || resp.Error == nil || resp.Error.Code != "CODEMODE_CONFIG" {
		t.Fatalf("expected 500 collision error, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAuthRoutesExcluded(t *testing.T) {
	fake := newFakeContext()
	fake.doc.Schema = []aperture.DocOutput{
		{Url: auth_paths.LOGIN, Type: "rest", Method: http.MethodPost},
		{Url: auth_paths.LOGOUT, Type: "rest", Method: http.MethodPost},
		{Url: auth_paths.REFRESH, Type: "rest", Method: http.MethodPost},
		{Url: "/v1/test/public", Type: "rest", Method: http.MethodPost},
	}

	Init(keyResolver).Bind(fake)

	rec, resp := doRequest(t, fake, http.MethodGet, "/codemode/public", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d: %s", rec.Code, rec.Body.String())
	}

	var docs Docs
	if err := json.Unmarshal(resp.Data, &docs); err != nil {
		t.Fatal(err)
	}
	if len(docs.Functions) != 1 || docs.Functions[0].Name != "v1_test_public" {
		t.Fatalf("auth routes must be excluded from docs: %+v", docs.Functions)
	}

	rec, resp = execute(t, fake, "public", `v1_auth_login({})`)
	if rec.Code != http.StatusBadRequest || resp.Error == nil || !strings.Contains(resp.Error.Message, "v1_auth_login") {
		t.Fatalf("auth route must not be callable: %d: %s", rec.Code, rec.Body.String())
	}
}

func TestExcludeCustomAndPrefixedPaths(t *testing.T) {
	fake := newFakeContext()
	fake.prefix = "/api"
	fake.doc.Schema = []aperture.DocOutput{
		{Url: "/v1/test/public", Type: "rest"},
		{Url: "/v1/auth/login", Type: "rest"},
		{Url: "/api/v1/auth/logout", Type: "rest"},
		{Url: "/v1/admin/secret", Type: "rest"},
	}

	New(Config{Key: keyResolver, Exclude: []string{"/v1/admin/secret/"}}).Bind(fake)

	rec, resp := doRequest(t, fake, http.MethodGet, "/codemode/public", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d: %s", rec.Code, rec.Body.String())
	}

	var docs Docs
	if err := json.Unmarshal(resp.Data, &docs); err != nil {
		t.Fatal(err)
	}
	if len(docs.Functions) != 1 || docs.Functions[0].Name != "v1_test_public" {
		t.Fatalf("excluded routes leaked into docs: %+v", docs.Functions)
	}
}
