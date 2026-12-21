package swagger

import (
	"fmt"
	"sort"
	"strings"

	"github.com/goaperture/goaperture/v2/api/aperture"
	"github.com/goaperture/goaperture/v2/api/tstree"
)

// Build строит OpenAPI-спецификацию из doc-схемы сервера.
func (p *Plugin) Build(doc aperture.DocResult, port int) *OpenAPI {
	spec := &OpenAPI{
		Openapi: "3.0.3",
		Info: Info{
			Title:       p.cfg.Title,
			Description: p.cfg.Description,
			Version:     p.cfg.Version,
		},
		Paths: Paths{},
	}

	if spec.Info.Title == "" {
		spec.Info.Title = "Aperture API"
	}
	if spec.Info.Version == "" {
		spec.Info.Version = "1.0.0"
	}

	serverURL := p.cfg.Server
	if serverURL == "" {
		serverURL = fmt.Sprintf("http://localhost:%d", port)
	}
	spec.Servers = []Server{{URL: serverURL}}

	// bearer-схема: сервер читает Authorization: Bearer <jwt>.
	// Замок вешается только на приватные роуты (PrivateAccess: true)
	// через operation.security — глобальный security не задаём,
	// иначе Swagger UI рисует замок на всех роутах.
	spec.Components = &Components{
		Schemas:         map[string]*Schema{},
		SecuritySchemes: map[string]Scheme{"bearerAuth": {Type: "http", Scheme: "bearer", BearerFormat: "JWT"}},
	}

	tags := map[string]bool{}

	// именованные tstree-типы -> components/schemas
	for _, named := range doc.Named {
		if named.Node == nil {
			continue
		}
		spec.Components.Schemas[named.Name] = nodeToSchema(named.Node)
	}

	for _, out := range doc.Schema {
		// ws-роуты в OpenAPI не описываются (есть callbacks, но пока не нужно)
		if out.Type == "ws" {
			continue
		}

		path := out.Url
		method := httpMethod(out.Method)

		if _, ok := spec.Paths[path]; !ok {
			spec.Paths[path] = &PathItem{}
		}
		item := spec.Paths[path]

		op := p.operation(out, tags)
		switch method {
		case "get":
			item.Get = op
		case "post":
			item.Post = op
		case "put":
			item.Put = op
		case "patch":
			item.Patch = op
		case "delete":
			item.Delete = op
		default:
			// "query" (route.Method пуст) — GET
			item.Get = op
		}
	}

	for name := range tags {
		spec.Tags = append(spec.Tags, Tag{Name: name})
	}
	sort.Slice(spec.Tags, func(i, j int) bool { return spec.Tags[i].Name < spec.Tags[j].Name })

	return spec
}

// operation строит Operation из DocOutput.
func (p *Plugin) operation(out aperture.DocOutput, tags map[string]bool) *Operation {
	alias, _ := splitUrlVersion(out.Url)
	tag := tagFromUrl(out.Url)
	tags[tag] = true

	op := &Operation{
		Tags:        []string{tag},
		Summary:     out.Description,
		Description: out.AccessKeyDescription,
		OperationID: alias + methodSuffix(out.Method),
		Responses:   Responses{},
	}

	// request: GET — query-параметры из полей Input, остальное — JSON body
	if out.TS != nil {
		inputSchema := nodeToSchema(&out.TS.Input)
		if httpMethod(out.Method) == "get" {
			for name, prop := range flattenObject(inputSchema) {
				op.Parameters = append(op.Parameters, Parameter{
					Name:     name,
					In:       "query",
					Required: !out.TS.Input.Optional[name],
					Schema:   prop,
				})
			}
			sortParameters(op.Parameters)
		} else {
			op.RequestBody = &RequestBody{
				Required: true,
				Content:  Content{"application/json": {Schema: inputSchema}},
			}
		}
	}

	// responses: 200 с обёрткой Response{data, pagination}.
	// error в 200 не попадает никогда: ошибки уходят отдельным HTTP-кодом
	// через exception.Catch (400/403/500...).
	var outputSchema *Schema
	if out.TS != nil {
		outputSchema = nodeToSchema(&out.TS.Output)
	}
	okSchema := responseSchema(outputSchema, out.WithPagination)

	op.Responses["200"] = &Response{
		Description: "OK",
		Content:     Content{"application/json": {Schema: okSchema}},
	}

	// errors из collector (паники exception.Fall в Prepare) -> 400, схема — CustomPanic.
	if len(out.Errors) > 0 {
		op.Responses["400"] = &Response{
			Description: strings.Join(out.Errors, "; "),
			Content:     Content{"application/json": {Schema: panicSchema()}},
		}
	}

	// прочие ошибки (NotAccess -> 403, undefined panic -> 500 и т.д.) — тот же CustomPanic.
	op.Responses["default"] = &Response{
		Description: "Ошибка (403/500 и т.п.), exception.CustomPanic",
		Content:     Content{"application/json": {Schema: panicSchema()}},
	}

	if out.AccessKey != "" {
		op.Security = []SecurityReq{{"bearerAuth": {}}}
	}

	return op
}

// responseSchema — обёртка Response{data, pagination}.
// data может быть nil (роут без Output) — заменяем на any.
func responseSchema(data *Schema, withPagination bool) *Schema {
	if data == nil {
		data = &Schema{}
	}

	resp := &Schema{
		Type:     "object",
		Required: []string{"data"},
		Properties: map[string]*Schema{
			"data": data,
		},
	}

	if withPagination {
		resp.Properties["pagination"] = &Schema{
			Type: "object",
			Properties: map[string]*Schema{
				"page":  {Type: "integer"},
				"size":  {Type: "integer"},
				"total": {Type: "integer"},
			},
		}
	}

	return resp
}

// nodeToSchema — tstree.Node -> OpenAPI Schema.
// Никогда не возвращает nil: null-схемы роняют ReDoc (reading '$ref').
func nodeToSchema(node *tstree.Node) *Schema {
	if node == nil {
		return &Schema{}
	}

	switch node.Kind {
	case tstree.KindRef:
		if node.Name == "" {
			return &Schema{}
		}
		return &Schema{Ref: "#/components/schemas/" + node.Name}

	case tstree.KindObject:
		s := &Schema{Type: "object", Properties: map[string]*Schema{}}
		for name, prop := range node.Props {
			child := nodeToSchema(&prop)
			if node.Optional[name] {
				child.nullable()
			}
			s.Properties[name] = child
		}
		// обязательные — все не-optional
		for name := range node.Props {
			if !node.Optional[name] {
				s.Required = append(s.Required, name)
			}
		}
		sort.Strings(s.Required)
		if len(s.Properties) == 0 {
			s.Properties = nil
			s.AdditionalProperties = &Schema{} // any
		}
		return s

	case tstree.KindArray:
		return &Schema{Type: "array", Items: nodeToSchema(node.Item)}

	case tstree.KindMap:
		return &Schema{
			Type:                 "object",
			AdditionalProperties: nodeToSchema(node.Item),
			Description:          mapKeyDoc(node.Name),
		}

	case tstree.KindUnion:
		s := &Schema{OneOf: []*Schema{}}
		for i := range node.Of {
			s.OneOf = append(s.OneOf, nodeToSchema(&node.Of[i]))
		}
		return s

	case tstree.KindEnum:
		enum := &Schema{Type: "string"}
		for i := range node.Of {
			enum.Enum = append(enum.Enum, node.Of[i].Type)
		}
		return enum

	case tstree.KindPrimitive:
		return primitiveToSchema(node.Type, node.Docs)
	}

	return &Schema{}
}

// panicSchema — exception.CustomPanic{message, code, permission?, status{code, text}}.
func panicSchema() *Schema {
	return &Schema{
		Type:     "object",
		Required: []string{"message", "code", "status"},
		Properties: map[string]*Schema{
			"message":    {Type: "string", Description: "Текст ошибки"},
			"code":       {Type: "string", Description: "Машиночитаемый код: ACCESS_DENIED, VALIDATION и т.п."},
			"permission": {Type: "string", Description: "Недостающее право (только для ACCESS_DENIED)"},
			"status": {Type: "object", Required: []string{"code", "text"}, Properties: map[string]*Schema{
				"code": {Type: "integer", Description: "HTTP-код"},
				"text": {Type: "string", Description: "HTTP-статус: Bad Request, Forbidden..."},
			}},
		},
	}
}

// nullable помечает схему optional-поля: OpenAPI 3.0 не имеет "optional",
// поля без required и так необязательны — method пустышка для ясности.
func (s *Schema) nullable() {}

// mapKeyDoc — описание для map-схем ({ [k: string]: T }).
func mapKeyDoc(keyName string) string {
	if keyName == "" || keyName == "string" {
		return ""
	}
	return "map key: " + keyName
}

// primitiveToSchema — маппинг tstree-примитивов на OpenAPI.
func primitiveToSchema(tsType, docs string) *Schema {
	// any — пустая схема (отсутствие type = любое значение)
	if tsType == "any" {
		return &Schema{Description: docs}
	}

	return &Schema{Type: tsType, Description: docs}
}

// flattenObject разворачивает корневой object-узел в map полей
// (для GET query-параметров). Не-object -> nil.
func flattenObject(s *Schema) map[string]*Schema {
	if s == nil || s.Type != "object" {
		return nil
	}
	return s.Properties
}

// sortParameters стабилизирует порядок query-параметров.
func sortParameters(params []Parameter) {
	sort.Slice(params, func(i, j int) bool { return params[i].Name < params[j].Name })
}

// httpMethod — route.Method ("query" | "POST" | ...) -> http-метод.
func httpMethod(m string) string {
	switch strings.ToUpper(m) {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
		return strings.ToLower(m)
	default:
		// "query" и пустая строка — дефолтный GET
		return "get"
	}
}

// methodSuffix — суффикс operationId (get/post/...), "query" -> "".
func methodSuffix(m string) string {
	hm := httpMethod(m)
	if hm == "get" {
		return ""
	}
	return strings.Title(hm) //nolint:staticcheck
}

// tagFromUrl — первая секция пути после версии как тег: /v1/users/list -> users.
func tagFromUrl(url string) string {
	parts := strings.Split(strings.Trim(url, "/"), "/")
	if len(parts) > 1 {
		return parts[1]
	}
	return parts[0]
}

// splitUrlVersion — /v1/users/list -> (UsersList, v1).
func splitUrlVersion(url string) (alias, version string) {
	parts := strings.Split(strings.Trim(url, "/"), "/")
	if len(parts) == 0 {
		return "", ""
	}
	if len(parts) == 1 {
		return aliasify(parts[0]), ""
	}
	return aliasify(strings.Join(parts[1:], "/")), parts[0]
}

// aliasify — users/list -> UsersList (как getAlias в aperture).
func aliasify(url string) string {
	parts := strings.Split(url, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		if len(part) > 0 {
			out = append(out, strings.ToUpper(part[:1])+part[1:])
		}
	}
	return strings.Join(out, "")
}
