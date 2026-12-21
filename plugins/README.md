# Plugins

Подключаемые модули для сервера aperture. Каждый плагин — отдельный Go-модуль:
устанавливается через `go get`, тянет только ядро (`goaperture/v2`) и ничего лишнего.
Ядро сервера не знает о плагинах ничего, кроме маленького интерфейса — тяжёлые
зависимости (OpenAPI, UI-движки и т.п.) не попадают в проект, если плагин не подключён.

```
plugins/
├── swagger/   # OpenAPI 3.0 + Swagger UI / Scalar / ReDoc (embed, офлайн)
└── codemode/  # JS-среда (goja) с доступом к роутам по permissions
```

---

## Подключение плагина

```bash
go get github.com/goaperture/goaperture/plugins/swagger@latest
```

```go
import "github.com/goaperture/goaperture/plugins/swagger"

// чейнинг до Run():
server.Plugin(swagger.New(swagger.Config{
    Title:   "My API",
    Version: "1.0.0",
    UI:      swagger.UISwagger, // UISwagger | UIScalar | UIReDoc | UINone
})).Run()
```

Плагинов можно подключить несколько — `Plugin()` вызывается цепочкой:

```go
server.Plugin(swagger.New(cfg)).Plugin(codemode.New()).Run()
```

Все плагины биндятся в `Run()` **до** `ListenAndServe`: сначала регистрируются
роуты сервера, auth, ws, metrics, `__doc__` — потом `Bind()` плагинов. Поэтому
плагин может перезаписать путь (последняя регистрация на mux выигрывает), но
по умолчанию не конфликтует ни с чем.

---

## Как это работает

### Интерфейс плагина (`v2/api/aperture/plugin.go`)

```go
type Plugin interface {
    // Name — имя плагина (для логов сервера).
    Name() string
    // Bind вызывается сервером один раз перед ListenAndServe.
    Bind(ctx PluginContext)
}

type PluginContext interface {
    // Doc — doc-схема всех роутов сервера (формат v3, tstree-деревья).
    Doc() DocResult
    // HandleFunc регистрирует handler плагина на mux сервера.
    // Паттерн как в net/http ServeMux: "GET /swagger" (метод опционален).
    HandleFunc(pattern string, handler http.HandlerFunc)
    // CallJSON вызывает handler роута без HTTP-auth (input декодируется из JSON).
    // Плагин сам отвечает за проверку доступа.
    CallJSON(ctx context.Context, path string, input []byte) (any, error)
    // Port — порт сервера.
    Port() int
    // Prefix — префикс роутов.
    Prefix() string
}
```

Пайплайн в `Run()`:

```
роуты → auth → ws → metrics → __doc__ → plugins.Bind(ctx) → ListenAndServe
```

### DocResult — что плагин знает о сервере

`ctx.Doc()` возвращает ту же схему, что `GET /__doc__` (version=3):

```go
type DocResult struct {
    Schema  []DocOutput    // все rest/ws-роуты
    Version int            // 3
    Token   string         // devToken (JWT для вызова роутов из доков)
    Named   []tstree.Named // именованные типы (дедупликация по reflect.Type)
}

type DocOutput struct {
    Url            string         // "/v1/users/list"
    Type           string         // "rest" | "ws"
    Method         string         // "query" (GET) | "POST" | "PUT" | ...
    Description    string         // описание роута (инфинитив)
    Input, Output  any            // живые примеры из Prepare-коллектора
    Errors         []string       // ошибки из exception.Fall (собраны в Prepare)
    AccessKey      string         // permission-ключ, если PrivateAccess
    WithPagination bool           // роут использует пагинацию
    Types          Types          // имена TS-типов: {Input: "UsersListInput", ...}
    TS             *tstree.Result // деревья типов input/output
}
```

Главное — `TS`: это рекурсивное дерево типов (`tstree.Node`), построенное ядром
из Go-типов через reflect, плюс реестр именованных типов (`Named`).

`tstree.Node`:

| Kind | Значение | OpenAPI-эквивалент |
|---|---|---|
| `KindRef` | ссылка на именованный тип (`Name`) | `$ref: #/components/schemas/<Name>` |
| `KindObject` | объект (`Props`, `Optional`) | `type: object` + `properties` + `required` |
| `KindArray` | массив (`Item`) | `type: array` + `items` |
| `KindMap` | словарь (`Name` — тип ключа, `Item`) | `additionalProperties` |
| `KindUnion` | объединение (`Of`) | `oneOf` |
| `KindEnum` | набор строк (`Of`) | `type: string` + `enum` |
| `KindPrimitive` | `Type`: string/number/boolean/any | примитивы JSON Schema |

---

## Как написать свой плагин

### 1. Структура модуля

Плагин — отдельный модуль внутри репозитория, с именем вида
`github.com/<user>/<repo>/plugins/<name>`:

```
plugins/my-plugin/
├── go.mod        # module github.com/user/repo/plugins/my-plugin
├── plugin.go     # реализация aperture.Plugin
└── ...
```

```go
// go.mod
module github.com/user/repo/plugins/my-plugin

go 1.27.0

require github.com/goaperture/goaperture/v2 v2.0.70
```

Версии такого модуля тегируются с префиксом каталога, например
`plugins/my-plugin/v0.1.0`.

### 2. Реализация

```go
package myplugin

import (
    "net/http"

    "github.com/goaperture/goaperture/v2/api/aperture"
)

type Config struct {
    Path string // путь handler'а, например "/debug"
}

type Plugin struct {
    cfg Config
}

func New(cfg Config) *Plugin { return &Plugin{cfg: cfg} }

func (p *Plugin) Name() string { return "my-plugin" }

func (p *Plugin) Bind(ctx aperture.PluginContext) {
    // схема доступна сразу:
    doc := ctx.Doc()
    _ = doc.Schema  // роуты
    _ = doc.Named   // типы

    // регистрируем свои handlers:
    ctx.HandleFunc(http.MethodGet+" "+p.cfg.Path, func(w http.ResponseWriter, r *http.Request) {
        w.Write([]byte("hello"))
    })
}
```

### 3. Подключение

```go
server.Plugin(myplugin.New(myplugin.Config{Path: "/debug"})).Run()
```

### Локальная разработка плагина

Если плагин лежит в том же репозитории (`plugins/<name>/`), добавь его в
`go.work` в корне — вложенные модули исключаются из родительской сборки автоматически:

```
go 1.27.0

use (
    .
    ./v2
    ./plugins/my-plugin
)
```

`go.work` в `.gitignore` — он локальный. В `go.mod` плагина при этом остаётся
чистая зависимость от опубликованной версии `v2`. Версия `go` в `go.work` должна
быть не ниже требований всех подключённых модулей (v2 требует `go 1.27`, поэтому
в примере `1.27`).

---

## Возможности и методы расширения

### Что даёт PluginContext

| Метод | Назначение |
|---|---|
| `Doc()` | Полная схема API: роуты, типы, permissions, пагинация |
| `HandleFunc()` | Регистрация handlers на mux сервера (GET/POST/...) |
| `Port()` | Порт для генерации absolute URL (servers, links) |
| `Prefix()` | Префикс роутов (если сервер за прокси с префиксом) |

### Идеи плагинов, которые ложатся на этот интерфейс

- **swagger** (готов) — OpenAPI + UI
- **codemode** — отдача схемы как инструмента для LLM (function calling / MCP):
  `Doc()` уже содержит всё нужное — типы, описания, примеры
- **postman / insomnia** — коллекция из той же схемы
- **ts-client** — генерация TypeScript-клиента (схема v3 — это ровно то,
  что фронтенд-генератор уже потребляет)
- **healthcheck / info** — `/health`, `/version` с метаданными сервера
- **mock** — сервер-заглушка, отвечающий примерами из `Input/Output` доков
- **rate-limit / ip-filter** — middleware-подобные обёртки над mux

### Ограничения дизайна

- `Bind` вызывается **один раз до старта** — плагин не может реагировать на
  запросы к роутам сервера напрямую (только через свои handlers)
- Плагин не может добавлять middleware ко всем роутам (`Middleware()` —
  отдельный метод сервера, вызывается пользователем)
- Схема строится на момент старта: роуты, добавленные после `Run()`, в доках
  не появятся (роуты добавляются до `Run()` по дизайну)
- Роуты сервера и плагина живут в одном mux: при конфликте путей побеждает
  последняя регистрация — выбирай префиксы (`/swagger`, `/codemode`, ...)

---

## plugins/swagger

OpenAPI 3.0-плагин. Строит спецификацию из `ctx.Doc()` один раз при старте.

```go
swagger.New(swagger.Config{
    Title:       "My API",            // default "Aperture API"
    Description: "...",               // описание в info
    Version:     "1.0.0",             // default "1.0.0"
    Path:        "/swagger/doc.json", // default
    Server:      "https://api.example.com", // default http://localhost:<port>
    UI:          swagger.UISwagger,   // UISwagger | UIScalar | UIReDoc | UINone
})
```

Маршруты (при дефолтном `Path`):

| Путь | Что отдаёт |
|---|---|
| `GET /swagger/doc.json` | OpenAPI 3.0.3 JSON |
| `GET /swagger` | HTML-страница выбранного движка |
| `GET /swagger/swagger-ui-bundle.js` | JS движка (embed) |
| `GET /swagger/swagger-ui.css` | CSS Swagger UI (embed) |

Движки UI зашиты в бинарник (`//go:embed`) — работают офлайн, без CDN.
`UINone` оставляет только JSON.

Конвертация DocOutput → OpenAPI:

- `Named` → `components/schemas` (дедупликация tstree сохраняется)
- `TS.Input` → `parameters` (GET, query) или `requestBody` (POST/PUT/...)
- `TS.Output` → `responses.200`, обёрнутый в `{data, error, pagination?}`
- `WithPagination` → `pagination: {page, size, total}` в схеме ответа
- `AccessKey` → `security: bearerAuth` (JWT Bearer)
- `Errors` → `responses.400.description`
- `Method: "query"` / пустой → `get`
- null-схемы и битые `$ref` вычищаются (`sanitizeRefs`) — ReDoc на них падает

---

## plugins/codemode

Плагин даёт LLM/клиенту выполнять JS-код в среде `goja` с доступом
к роутам aperture. Доступ определяется по `key` через callback:

```go
server.Plugin(codemode.Init(func(key string) auth.Permissions {
    // можно вернуть permissions или вызвать exception.Fall для неизвестного ключа
    return auth.Permissions{"read-all"}
})).Routes(&routes.Routes).Run()
```

Есть `New(codemode.Config{Key: ..., Path: "/codemode", Timeout: 5 * time.Second})`.

### Endpoints

| Путь | Что делает |
|---|---|
| `GET /codemode/{key}` | JSON-описание доступных JS-функций + контракт execute |
| `POST /codemode/{key}/execute` | выполняет JS-код из тела (`text/plain` или `{"code": "..."}`) |

`/codemode` отдаёт только публичные роуты и приватные, для которых
`permissions.Check(route.AccessKey)` истинно. Имена JS-функций — путь
в snake_case:

```
/v1/hello/private-world -> v1_hello_private_world
```

Метод принимает один объект-аргумент:

```js
v1_hello_private_world()
v1_hello_run_with_params({name: "igor"})
```

Функции роутов **синхронные** — `await` перед ними не нужен (в описании
execute есть поле `"sync": true`). LLM-агенты часто всё равно пишут
`await v1_hello_private_world(...)`: top-level `await` в goja даёт SyntaxError,
поэтому плагин такой код оборачивает в `async`-функцию для совместимости.
`await` внутри `async`-функции работает как обычно.

В JS-среде доступны только `log(...)` и разрешённые функции роутов.
Каждый аргумент `log` сериализуется в JSON и добавляется отдельной строкой:

```js
log("hello")
log([123])
```

Ответ execute:

```json
{"data": ["\"hello\"", "[123]"]}
```

Ошибки возвращаются в стандартной обёртке aperture `{"error": ...}`.
Выполнение ограничено таймаутом (`Config.Timeout`, по умолчанию 5 секунд)
и размером кода (256 KB). Роуты вызываются через `PluginContext.CallJSON`,
поэтому HTTP-JWT для них не нужен — плагин сам проверяет permissions по `key`.
