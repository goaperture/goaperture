package swagger

// OpenAPI 3.0 — минимальный набор типов, нужный для генерации спецификации.
// Не используем готовые библиотеки kin-openapi/swaggo: схема строится из
// tstree-дерева, а не из аннотаций исходного кода.

type OpenAPI struct {
	Openapi    string        `json:"openapi"`
	Info       Info          `json:"info"`
	Servers    []Server      `json:"servers,omitempty"`
	Paths      Paths         `json:"paths"`
	Components *Components   `json:"components,omitempty"`
	Tags       []Tag         `json:"tags,omitempty"`
	Security   []SecurityReq `json:"security,omitempty"`
}

type Info struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Version     string `json:"version"`
}

type Server struct {
	URL string `json:"url"`
}

type Tag struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type SecurityReq map[string][]string

// Paths — map нельзя сериализовать с порядком; порядок не критичен
// (инструменты сортируют сами), но для стабильного вывода ключи сортируем
// при генерации через orderedPaths.
type Paths map[string]*PathItem

type PathItem struct {
	Get    *Operation `json:"get,omitempty"`
	Post   *Operation `json:"post,omitempty"`
	Put    *Operation `json:"put,omitempty"`
	Patch  *Operation `json:"patch,omitempty"`
	Delete *Operation `json:"delete,omitempty"`
}

type Operation struct {
	Tags        []string    `json:"tags,omitempty"`
	Summary     string      `json:"summary,omitempty"`
	Description string      `json:"description,omitempty"`
	OperationID string      `json:"operationId,omitempty"`
	Parameters  []Parameter `json:"parameters,omitempty"`
	RequestBody *RequestBody `json:"requestBody,omitempty"`
	Responses   Responses   `json:"responses"`
	Security    []SecurityReq `json:"security,omitempty"`
}

type Parameter struct {
	Name        string  `json:"name"`
	In          string  `json:"in"` // query | path | header | cookie
	Description string  `json:"description,omitempty"`
	Required    bool    `json:"required,omitempty"`
	Schema      *Schema `json:"schema,omitempty"`
}

type RequestBody struct {
	Description string             `json:"description,omitempty"`
	Required    bool               `json:"required,omitempty"`
	Content     Content `json:"content"`
}

type Responses map[string]*Response

type Response struct {
	Description string             `json:"description"`
	Content     Content `json:"content,omitempty"`
}

type Content map[string]MediaType

type MediaType struct {
	Schema   *Schema               `json:"schema,omitempty"`
	Example  any                   `json:"example,omitempty"`
	Examples map[string]ExampleVal `json:"examples,omitempty"`
}

type ExampleVal struct {
	Summary     string `json:"summary,omitempty"`
	Value       any    `json:"value,omitempty"`
	Description string `json:"description,omitempty"`
}

type Components struct {
	Schemas         map[string]*Schema `json:"schemas,omitempty"`
	SecuritySchemes map[string]Scheme  `json:"securitySchemes,omitempty"`
}

type Scheme struct {
	Type        string `json:"type"` // http | apiKey | oauth2 | openIdConnect
	Scheme      string `json:"scheme,omitempty"`
	BearerFormat string `json:"bearerFormat,omitempty"`
	In          string `json:"in,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

// Schema — JSON Schema dialect (OpenAPI 3.0 Schema Object).
type Schema struct {
	// ref — $ref на components/schemas.
	Ref   string `json:"$ref,omitempty"`
	OneOf []*Schema `json:"oneOf,omitempty"`
	AnyOf []*Schema `json:"anyOf,omitempty"`
	AllOf []*Schema `json:"allOf,omitempty"`

	Type        string             `json:"type,omitempty"` // object | array | string | number | boolean | integer
	Format      string             `json:"format,omitempty"`
	Description string             `json:"description,omitempty"`
	Enum        []string           `json:"enum,omitempty"`
	Default     any                `json:"default,omitempty"`
	Example     any                `json:"example,omitempty"`
	Nullable    bool               `json:"nullable,omitempty"`

	// object
	Properties               map[string]*Schema `json:"properties,omitempty"`
	AdditionalProperties     *Schema            `json:"additionalProperties,omitempty"`
	Required                 []string           `json:"required,omitempty"`

	// array/map
	Items *Schema `json:"items,omitempty"`
}
