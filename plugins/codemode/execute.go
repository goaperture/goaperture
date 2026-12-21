package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/dop251/goja"
	"github.com/goaperture/goaperture/v2/api/auth"
	"github.com/goaperture/goaperture/v2/exception"
)

// ExecuteInput — JSON-тело POST /codemode/{key}/execute.
// Обычный text/plain тоже поддерживается: тело считается кодом как есть.
type ExecuteInput struct {
	Code string `json:"code"`
}

func (p *Plugin) handleExecute(w http.ResponseWriter, r *http.Request) {
	defer exception.Catch(&w)

	if p.routeErr != nil {
		exception.Fall(p.routeErr.Error(), "CODEMODE_CONFIG", http.StatusInternalServerError)
	}

	key := r.PathValue("key")
	if key == "" {
		exception.Fall("key is required", "VALIDATION", http.StatusBadRequest)
	}

	code, err := readCode(r)
	if err != nil {
		exception.Fall(err, "VALIDATION", http.StatusBadRequest)
	}
	if strings.TrimSpace(code) == "" {
		exception.Fall("code is required", "VALIDATION", http.StatusBadRequest)
	}

	logs, err := p.execute(r.Context(), p.permissions(key), code)
	if err != nil {
		exception.Fall(err, "CODEMODE_EXECUTE", http.StatusBadRequest)
	}

	writeData(w, logs)
}

// readCode читает код из тела. text/plain (и любой не-JSON) — код как есть,
// application/json — {"code": "..."} для совместимости с JSON-клиентами.
func readCode(r *http.Request) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r.Body, MaxCodeSize+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxCodeSize {
		return "", fmt.Errorf("code exceeds %d bytes", MaxCodeSize)
	}

	if strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		var input ExecuteInput
		if err := json.Unmarshal(data, &input); err != nil {
			return "", err
		}
		return input.Code, nil
	}

	return string(data), nil
}

func (p *Plugin) execute(ctx context.Context, permissions auth.Permissions, code string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, p.timeout())
	defer cancel()

	vm := goja.New()
	logs := make([]string, 0)

	if err := vm.Set("log", logFunc(&logs)); err != nil {
		return nil, err
	}

	for name, out := range p.routes {
		if out.AccessKey != "" && !permissions.Check(out.AccessKey) {
			continue
		}
		if err := p.bindFunction(vm, ctx, name, out.Url); err != nil {
			return nil, err
		}
	}

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			vm.Interrupt(ctx.Err())
		case <-done:
		}
	}()
	defer close(done)

	program, err := compileCode(code)
	if err != nil {
		return logs, err
	}

	value, err := vm.RunProgram(program)
	if err != nil {
		return logs, err
	}

	return logs, promiseError(value)
}

// compileCode компилирует код как обычный скрипт. LLM-агенты часто вызывают
// синхронные функции роутов с await; такой top-level await не поддерживается
// goja и даёт SyntaxError. Для совместимости такой код оборачивается в
// async-функцию — внутри неё await над синхронным результатом работает.
func compileCode(code string) (*goja.Program, error) {
	program, err := goja.Compile("codemode", code, false)
	if err == nil || !strings.Contains(code, "await") {
		return program, err
	}

	wrapped, wrapErr := goja.Compile("codemode", "(async function(){\n"+code+"\n})()", false)
	if wrapErr != nil {
		return nil, fmt.Errorf("%w (функции роутов синхронные, await не нужен)", err)
	}

	return wrapped, nil
}

// promiseError превращает отклонённый promise в ошибку execute: иначе асинхронный
// код с await молча завершался бы успехом с пустым логом.
func promiseError(value goja.Value) error {
	if value == nil {
		return nil
	}

	promise, ok := value.Export().(*goja.Promise)
	if !ok || promise.State() != goja.PromiseStateRejected {
		return nil
	}

	if err, ok := promise.Result().Export().(error); ok {
		return err
	}

	return errors.New(promise.Result().String())
}

func logFunc(logs *[]string) func(goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		for _, arg := range call.Arguments {
			*logs = append(*logs, jsonLine(arg))
		}
		return goja.Undefined()
	}
}

func jsonLine(v goja.Value) string {
	exported := v.Export()
	data, err := json.Marshal(exported)
	if err != nil {
		return fmt.Sprintf("%v", exported)
	}
	return string(data)
}

func (p *Plugin) bindFunction(vm *goja.Runtime, ctx context.Context, name, path string) error {
	return vm.Set(name, func(call goja.FunctionCall) goja.Value {
		var raw []byte

		if len(call.Arguments) > 0 {
			arg := call.Arguments[0]
			if !goja.IsUndefined(arg) && !goja.IsNull(arg) {
				data, err := json.Marshal(arg.Export())
				if err != nil {
					panic(vm.NewGoError(fmt.Errorf("codemode: encode %s input: %w", name, err)))
				}
				raw = data
			}
		}

		result, err := p.callRoute(ctx, path, raw)
		if err != nil {
			panic(vm.NewGoError(err))
		}

		return toJSValue(vm, result)
	})
}

func (p *Plugin) callRoute(ctx context.Context, path string, raw []byte) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			if v, ok := r.(error); ok {
				err = v
				return
			}
			err = fmt.Errorf("%v", r)
		}
	}()

	return p.ctx.CallJSON(ctx, path, raw)
}

func toJSValue(vm *goja.Runtime, value any) goja.Value {
	if value == nil {
		return goja.Null()
	}

	data, err := json.Marshal(value)
	if err != nil {
		return vm.ToValue(value)
	}

	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return vm.ToValue(value)
	}

	return vm.ToValue(decoded)
}
