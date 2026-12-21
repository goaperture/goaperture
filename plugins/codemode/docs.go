package codemode

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"unicode"

	"github.com/goaperture/goaperture/v2/api/aperture"
	"github.com/goaperture/goaperture/v2/api/auth"
	"github.com/goaperture/goaperture/v2/api/tstree"
	"github.com/goaperture/goaperture/v2/exception"
	"github.com/goaperture/goaperture/v2/response"
)

// FunctionDoc — описание одной JS-функции.
type FunctionDoc struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Method      string `json:"method"`
	Description string `json:"description,omitempty"`
	Permission  string `json:"permission,omitempty"`
	InputType   string `json:"inputType,omitempty"`
	OutputType  string `json:"outputType,omitempty"`
	Signature   string `json:"signature"`
	Input       any    `json:"input,omitempty"`
	Output      any    `json:"output,omitempty"`
}

// ParamDoc — параметр endpoint'а execute.
type ParamDoc struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

// ExecuteDoc — описание /codemode/execute.
type ExecuteDoc struct {
	Method      string     `json:"method"`
	Path        string     `json:"path"`
	Description string     `json:"description"`
	Sync        bool       `json:"sync"`
	Params      []ParamDoc `json:"params"`
}

// Docs — ответ GET /codemode.
type Docs struct {
	Functions []FunctionDoc  `json:"functions"`
	Types     []tstree.Named `json:"types,omitempty"`
	Execute   ExecuteDoc     `json:"execute"`
}

func (p *Plugin) handleDocs(w http.ResponseWriter, r *http.Request) {
	defer exception.Catch(&w)

	if p.routeErr != nil {
		exception.Fall(p.routeErr.Error(), "CODEMODE_CONFIG", http.StatusInternalServerError)
	}

	key := r.PathValue("key")
	if key == "" {
		exception.Fall("key is required", "VALIDATION", http.StatusBadRequest)
	}

	writeData(w, p.buildDocs(p.permissions(key), key))
}

func (p *Plugin) buildDocs(permissions auth.Permissions, key string) Docs {
	functions := make([]FunctionDoc, 0, len(p.routes))

	for _, out := range p.routes {
		if out.AccessKey != "" && !permissions.Check(out.AccessKey) {
			continue
		}

		functions = append(functions, functionDoc(out))
	}

	sort.Slice(functions, func(i, j int) bool {
		return functions[i].Name < functions[j].Name
	})

	return Docs{
		Functions: functions,
		Types:     p.doc.Named,
		Execute: ExecuteDoc{
			Method:      http.MethodPost,
			Path:        p.executePath(key),
			Sync:        true,
			Description: "Выполнить JS-код в codemode. Функции роутов синхронные: вызывайте их без await (await нужен только внутри async-функции). Каждый аргумент log(...) добавляет строку в data.",
			Params: []ParamDoc{
				{Name: "code", Type: "string", Required: true},
			},
		},
	}
}

func (p *Plugin) executePath(key string) string {
	return p.base + "/" + url.PathEscape(key) + "/execute"
}

func functionDoc(out aperture.DocOutput) FunctionDoc {
	name := jsName(out.Url)
	doc := FunctionDoc{
		Name:        name,
		Path:        out.Url,
		Method:      out.Method,
		Description: out.Description,
		Permission:  out.AccessKey,
		InputType:   out.Types.Input,
		OutputType:  out.Types.Output,
		Signature:   signature(name, out.Types.Input),
	}

	if out.TS != nil {
		doc.Input = &out.TS.Input
		doc.Output = &out.TS.Output
	}

	return doc
}

func signature(name, inputType string) string {
	if inputType == "" {
		return name + "()"
	}
	return name + "(input?: " + inputType + ")"
}

// jsName — /v1/hello/private-world -> v1_hello_private_world.
func jsName(path string) string {
	s := strings.Trim(path, "/")

	var b strings.Builder
	lastUnderscore := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
			lastUnderscore = false
			continue
		}
		if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}

	return strings.Trim(b.String(), "_")
}

func writeData(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response.Create(data))
}
