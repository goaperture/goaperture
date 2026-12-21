# GoAperture — описание проекта

GoAperture — Go-фреймворк для построения API с file-based маршрутизацией, встроенной JWT-аутентификацией, WebSocket/SSE и автоматической генерацией документации (включая дерево TypeScript-типов). Репозиторий — Go workspace с двумя поколениями фреймворка и плагинами.

## Структура репозитория

```
.
├── main.go, cmd/, lib/        # v1 (legacy, module github.com/goaperture/goaperture)
├── v2/                        # актуальная версия (module github.com/goaperture/goaperture/v2)
├── plugins/swagger/           # плагин OpenAPI 3.0 (отдельный module)
├── plugins/README.md          # документация по плагинам
├── go.work                    # workspace: ., ./plugins/swagger, ./v2
└── readme.md
```

`go.work` в `.gitignore` (локальный); при подключении плагинов из `plugins/<name>/` его нужно добавить в `use`.

## v2 (основной модуль)

Требует Go 1.27. Зависимости: `coder/websocket`, `dave/jennifer`, `golang-jwt/jwt/v5`, `prometheus/client_golang`, `spf13/cobra`.

### Пакеты

| Путь | Назначение |
|---|---|
| `v2/api/aperture` | Ядро: сервер `Api[P]`, роуты, handler'ы, документация, плагины, SSE |
| `v2/api/auth` | JWT-аутентификация, permissions, login/logout/refresh |
| `v2/api/auth_rsa` | Загрузка RSA-ключей из PEM |
| `v2/api/auth/auth_paths` | Константы путей auth (`/v1/auth/login|logout|refresh`) |
| `v2/api/params` | Разбор входа: GET → query-параметры, остальное → JSON body |
| `v2/api/client` | Данные запроса в `context`: request, response, token, pagination |
| `v2/api/collector` | Сбор примеров (inputs/outputs/errors) через `Prepare` |
| `v2/api/tstree` | Дерево TS-типов из Go-типов (reflect) + реестр именованных типов |
| `v2/api/sse` | SSE-хаб: подписки, публикация, поток `text/event-stream` |
| `v2/ws/aperture` | WebSocket-роуты, комнаты/топики, broadcast |
| `v2/response` | `Response{data, redirect, error, pagination}`, `Pagination`, `Success` |
| `v2/exception` | `Fall`, `NotAccess`, `Catch`, `OnFall`, `CustomPanic` |
| `v2/metrics` | Регистрация `/metrics` (Prometheus) |
| `v2/templates` | Шаблоны файлов роутов и `CreateRoute` |
| `v2/generate` | Генерация `routes/routes.go` и `ws/websockets.go` |
| `v2/cmd` | Cobra-команды CLI `a2` |
| `v2/cli/a2` | Точка входа CLI `a2` |
| `v2/skills` | Embed-скилл `a2` (инструкция для AI-агента) |

### Сервер и пайплайн

```go
var Server = aperture.Api[Payload]{
    Port:    3003,
    Auth:    &Auth,
    Metrics: true,
}
api.Server.Routes(&routes.Routes).Plugin(swagger.New(cfg)).Run()
```

Цепочка сеттеров: `SetPort`, `SetToken`, `Routes`, `WebSockets`, `Middleware`, `Plugin`.

`Api.Run()` регистрирует на `http.ServeMux` по порядку:
1. REST-роуты (`route.Handler(secret, AccessPrefix)`);
2. auth-handlers (`/v1/auth/*`), если `Auth != nil`;
3. WebSocket-хендлеры;
4. `/metrics`, если `Metrics: true`;
5. `GET /__doc__` (требует `Token`; query/body `{token, version}`);
6. `Plugin.Bind(ctx)` для каждого плагина;
7. `http.ListenAndServe` (обёрнут в `Middleware`, если задан).

### Роут

```go
var HelloWorld = aperture.Route[HelloWorldInput, HelloWorldOutput]{
    Method:        "", // пусто/query => GET в доках; иначе POST/PUT/...
    Description:   "Получить приветствие", // инфинитив, попадает в доки
    PrivateAccess: false,
    AccessDescription: "...",
    Handler:       func(ctx context.Context, input HelloWorldInput) HelloWorldOutput { ... },
    Prepare:       func(cl *aperture.CL[HelloWorldInput, HelloWorldOutput]) { ... },
    Types:         aperture.Types{Input: "...", Output: "..."},
}
```

- `Handle(route)` оборачивает роут в `Switch` (handler + `DirectCall` + `PrepareCall`).
- `Api.DirectCall(ctx, path, input)` / `DirectCallX` вызывают handler без HTTP; для приватных роутов проверяют JWT из `context` и permissions так же, как HTTP-handler.
- `Route.Push(key, data)` — публикация в SSE.

### HTTP-обработка (`mainHandler`)

Порядок: перехват паник через `exception.Catch` → парсинг Bearer-JWT → проверка `PrivateAccess` (access key из URL + `payload.Permissions.CheckX`) → обогащение context (request, response, pagination, sse, token) → `params.GetInput[I](r)` → вызов `Handler` → ответ `Response{data, pagination?}` JSON. `nil`-результат не отдаётся. Если включён SSE-ключ, ответ уходит в поток через `sse.Run`.

Формат ответа:
```json
{"data": ..., "error": {"message": "...", "code": 400}, "pagination": {"page":1,"size":10,"total":100}}
```
Ошибки бросаются паникой: `exception.Fall(msg, code, status)` или `exception.NotAccess(permission)`; `exception.Catch` превращает `CustomPanic` в HTTP-код и JSON `{error: {message, code, permission?, status:{code,text}}}`. `exception.OnFall(cb)` — хук для обработки/логирования.

### Вход и context

- `params.GetInput[I]`: GET — поля из query по `json`-тегу (string/int/bool), остальные методы — JSON из body.
- `client` пакет: `WithRequest/GetRequest`, `WithResponse/GetResponse`, `WithToken/GetToken`, `WithPagination/SetPagination/GetPagination`.
- `Api.Request(ctx)`, `Api.Response(ctx)`, `Api.GetClientPayload(ctx)` (из JWT), `GetClientPayloadX` (паника `NotAccess`), `CreateClientAccessToken(ctx, id)`.
- Пагинация: handler вызывает `SetPagination(ctx, ...)`; в ответ автоматически добавляется `pagination`. Для ent ORM есть шаблон `pagination.tmpl` (см. `a2 ent-templates-export`).

### Аутентификация

`auth.Auth[Payload]`:
- `Login(login, password) ID`, `GetPayload(id) Payload`;
- подпись — `Secret` (HS256) или `RSA{Public, Private}` (RS256), ключи через `auth_rsa.LoadPrivateKey/LoadPublicKey`;
- `LiveTime{AccessKey, RefreshKey}` (минуты; access по умолчанию 5 мин, refresh — 7 дней);
- refresh-токен в HttpOnly cookie `RefreshToken` с `SameSite=Strict`, `Path` = префикс + `/v1/auth/refresh`;
- `UserId` включает devToken: `/__doc__` отдаёт JWT этого пользователя (жизнь 7 дней) для вызова приватных роутов из Prepare/фронтенда;
- `PrivateAccess` проверяет `auth.TempPayload{Permissions}`; access key = путь без ведущего `/v1` (или с `AccessPrefix`), `/` и `-` → `_`, lower case (например `/v1/hello/private-world` → `hello_private_world`).
- `ParseAccessToken(r)` читает `Authorization: Bearer <jwt>`.

### Документация `/__doc__`

`GET /__doc__` (нужен `api.Token`) с параметрами `token` и `version` (2 или 3, по умолчанию 3).

`CollectDocsV3()` возвращает `DocResult{Schema []DocOutput, Version: 3, Token, Named []tstree.Named}`. Для каждого роута вызывается `PrepareCall`: создаётся `collector.Collector[I, O]`, выполняется пользовательский `Prepare`, снимается `RouteDump` (inputs, outputs, errors, WithPagination) и строится `TS`-дерево.

`Prepare` (выполняется только при сборе доков, не на HTTP-запросах):
- `cl.Execute(input)` — реально вызывает handler (ctx с devToken и пагинацией); паники попадают в `Errors`;
- `cl.Entry(input)` — регистрирует вход без вызова handler, в паре с `Expect(output)` / `ExpectArray(output)`.

Версия 2 (`CollectDocsV2`) — legacy-формат (`alias`, `inputType/outputType` с ключами `___TYPE__`, `permission`).
Auth-доки (`/v1/auth/login|logout|refresh`) добавляются автоматически, если задан `Auth.Login`.

### tstree (TypeScript-типы)

Реестр `Registry` общий на весь дамп, дедупликация по `reflect.Type` (один Go-тип = одно имя). Узлы `Node`: `ref`, `object` (props/optional), `array`, `map`, `union`, `enum`, `primitive` (`string|number|boolean|any`; `time.Time` → string ISO, `uuid.UUID` → string, `json.RawMessage` декодируется из живого примера, `[]byte` → number[]).

- Имена по умолчанию: `<Alias>Input` / `<Alias>Output` (алиас — CamelCase URL после версии); переопределяются `Route.Types` или тегами структуры `ts:"Name"`, `ts-item:"Name"`.
- Embedded-структуры разворачиваются по семантике `encoding/json`; `json:"-"` и unexported пропускаются; указатель/`omitempty` → optional.
- `Registry.SkipField` — хук для исключения системных полей (например, ent).
- `maxDepth = 32`, защита от рекурсии, канонизация (сортировка props/union) для стабильного вывода.

### SSE

- В handler: `api.Server.SetStreamKey(ctx, "chat/1")` → ответ становится SSE-потоком (при `Accept: text/event-stream`).
- `Route.Push(key, data)` публикует событие по ключу `<routePtr>:<key>` (в `Route.Push` полный ключ формируется как `%p:%s`).
- Хаб в `v2/api/sse`: буферизованные каналы, медленные клиенты пропускают сообщения, каналы не закрываются.

### WebSocket

`ws.WebSockets` — map путь → `SocketSwitch`. Конструктор `ws.Handle(ws.WebSocket{...})`. Опции: `Open`, `Message`, `Close`, `OnPublish`, `IdleTimeout` (мин, по умолчанию 3), `PrivateAccess`, `Description`, `GetSequre`.
Протокол JSON-сообщений: `{"type":"subscribe","topic":"..."}` — подписка; `{"topic":"...","data":...}` — публикация всем, кроме отправителя; иначе — `Message`. Сервер: `conn.Publish(topic, msg)`, `conn.SendText(str)`, `ws.Publish(topic, msg)`.
Топики со схемой: `sockets.CreateTopic[Message](ws, sockets.Topic[Message]{Prefix, OnPublish, Prepare})`; `Topic.Publish(suffix, msg)`.

### Плагины

Интерфейс `aperture.Plugin{Name() string; Bind(PluginContext)}`; `PluginContext`: `Doc() DocResult`, `HandleFunc(pattern, handler)` (паттерн в стиле `net/http`: `"GET /path"`), `Port()`, `Prefix()`. Ядро не зависит от плагинов; плагин — отдельный Go-модуль.

`plugins/swagger` — OpenAPI 3.0.3 из `DocResult`: `Named` → `components/schemas`, `TS.Input` → query-параметры (GET) или `requestBody` (JSON), `TS.Output` → `responses.200` в обёртке `{data, pagination?}`, `AccessKey` → `bearerAuth` security, `Errors` → `400`, `default` → схема `CustomPanic`. UI-движки `UISwagger | UIScalar | UIReDoc | UINone`, ассеты зашиты через `embed` (офлайн). Маршруты: `GET /swagger/doc.json`, `GET /swagger`, JS/CSS рядом. `sanitizeRefs` чистит битые `$ref`.

### CLI `a2`

Установка: `go install github.com/goaperture/goaperture/v2/cli/a2@latest`.
Команды:
- `a2 init [path]` — развернуть шаблон проекта (`api/server.go`, `api/auth.go`, примеры роутов v1/Hello);
- `a2 generate [-a app] [-p api]` — перегенерировать `api/routes/routes.go` и `api/ws/websockets.go` по файлам (первая папка должна быть версией `vN`);
- `a2 add-route [name] [description] [-n,-d,-s]` — создать обычный роут в текущей папке;
- `a2 add-sse [...]` — заготовка SSE-роута (пока шаблон с нереализованным `EventsHandler`);
- `a2 crud [path] [name] [description]` — 4 роута Create/Get/Update/Delete;
- `a2 install-skill` — установить скилл `a2` в `~/.agents/skills/a2`;
- `a2 ent-templates-export` — создать `pagination.tmpl` для ent ORM (`Paginate(ctx, page, size)`);
- `a2 version`.

Особенности генерации: URL строятся из пути файла в kebab-case (`api/routes/v1/Hello/HelloWorld.go` → `/v1/hello/hello-world`), имя пакета = имя папки; пакет с маленькой буквы форсирует `PrivateAccess: true`. После добавления роутов нужно запускать `a2 generate`.

## v1 (legacy)

Корневой модуль `github.com/goaperture/goaperture` (Go 1.24.1): `cmd/` (Cobra CLI `goaperture` с `generate`), `lib/aperture` (ранняя версия сервера с `Route`, `Aperture`, JWT/permissions, `/__doc__`), `lib/generate`, `lib/params`. Сохраняется для обратной совместимости; новый код и документация ориентированы на `v2`.

## Разработка

```bash
cd v2
go build ./...
go test ./...          # тесты есть в api/tstree
go build -o dist/a2 main.go   # Makefile: prod кладёт бинарь в ~/go/bin
```

- Язык документации/сообщений об ошибках — русский (сообщения в `exception`, описания CLI).
- Стиль: небольшие пакеты, generic-типы для типизации входов/выходов и payload, chainable-сеттеры сервера.
- При изменении схемы документации учитывайте совместимость `DocResult` v3 и конвертера v2 (`shema_convert_to_v2.go`), а также плагин swagger (использует `aperture.DocResult`).
- Plugin-модули не должны тянуть зависимости в ядро: всё общение через `aperture.Plugin`/`PluginContext`.
