# a2 quick reference

## Commands

| Command | Description |
|---------|-------------|
| `a2 init` | Scaffold a project |
| `a2 init ./dir` | Scaffold into a directory |
| `a2 generate` | Regenerate route files |
| `a2 generate -a app` | Explicit go module name |
| `a2 generate -p api` | Explicit folder with routes/ and ws/ |
| `a2 add-route Name "Desc"` | Add a route in the current folder |
| `a2 add-route Name "Desc" -s` | Add a private route |
| `a2 crud <path> Name "Desc"` | Create Create/Get/Update/Delete routes in a folder |
| `a2 install-skill` | Install this skill into `~/.agents/skills/a2` |
| `a2 ent-templates-export` | Create ent `pagination.tmpl` in the current folder |
| `a2 version` | Print version |

## Flags

| Flag | Description |
|------|-------------|
| `-n, --name` | Route name (add-route) |
| `-d, --description` | Route description (add-route) |
| `-s, --sequre` | Private route (requires auth) |

## Minimal workflow

```bash
go install github.com/goaperture/goaperture/v2/cli/a2@latest

a2 init
go mod init app && go mod tidy

cd api/routes/v1/Hello
a2 add-route MyRoute "Description"
cd ../../..

a2 generate
```

## Private routes

The `-s`/`--sequre` flag adds `PrivateAccess: true`:

```go
var AdminPanel = aperture.Route[AdminPanelInput, AdminPanelOutput]{
	Description:   "Admin panel",
	PrivateAccess: true, // requires authorization
	Handler:       AdminPanelHandler,
}
```

Permissions are checked against `auth.Permissions` in `Payload`. Access key = URL with `/` → `_` (e.g. `hello_private_world`).

Note: a package (folder) name starting with a lowercase letter forces `PrivateAccess: true` on all its routes.

## Docs endpoint

Set a token to expose it:

```go
api.Server.SetToken("dev-token").Routes(&routes.Routes).Run()
```

```
POST /__doc__  {"token": "dev-token", "version": 3}
```

Returns the full schema: routes with samples, TS type trees (`ts`), named types (`named`), auth docs, and the dev JWT (when `Auth.UserId` is set).

## Prepare hook (doc samples + TS types)

```go
Prepare: func(cl *aperture.CL[MyInput, MyOutput]) {
	cl.Execute(MyInput{Foo: "bar"})                  // real handler run
	cl.Entry(MyInput{}).Expect(MyOutput{...})        // sample without a run
	cl.Entry(MyInput{}).ExpectArray([]MyItem{...})   // array sample
}
```

Runs only when docs are collected, not on HTTP requests. Panics land in the dump's `Errors`.

## Custom TS type names

```go
Types: aperture.Types{Input: "CustomIn", Output: "CustomOut"},   // per route
// struct tags: ts:"Name" (field type), ts-item:"Name" (slice/map elements)
```

## Pagination with ent ORM

```bash
# 1. In the folder with ent's generate.go:
a2 ent-templates-export

# 2. Add to the entc generate directive:
--template ./ent
```

```go
func GetOrdersHandler(ctx context.Context, input GetOrdersInput) GetOrdersOutput {
	return db.Client.Order.Query().Paginate(ctx, input.Page, 10).AllX(ctx)
}
```

The framework wraps every handler ctx with pagination — calling `Paginate` adds `pagination: {page, size, total}` to the response automatically.

## Skill installation

```bash
a2 install-skill
ls ~/.agents/skills/a2/
```
