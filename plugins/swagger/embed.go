package swagger

import (
	"bytes"
	"embed"
	"net/http"
	"time"
)

// UI-движки зашиты в бинарник: работают без интернета и CDN.
//
//go:embed swagger/swagger-ui-bundle.js
var swaggerUIFS embed.FS

//go:embed swagger/swagger-ui.css
var swaggerCSSFS embed.FS

//go:embed scalar/scalar.min.js
var scalarFS embed.FS

//go:embed redoc/redoc.standalone.js
var redocFS embed.FS

// assets — имя файла в раздаче -> путь внутри модуля + content-type.
var assets = map[string]struct {
	file    string
	fs      embed.FS
	content string
}{
	"swagger-ui-bundle.js": {file: "swagger/swagger-ui-bundle.js", fs: swaggerUIFS, content: "application/javascript; charset=utf-8"},
	"swagger-ui.css":       {file: "swagger/swagger-ui.css", fs: swaggerCSSFS, content: "text/css; charset=utf-8"},
	"scalar.min.js":        {file: "scalar/scalar.min.js", fs: scalarFS, content: "application/javascript; charset=utf-8"},
	"redoc.standalone.js":  {file: "redoc/redoc.standalone.js", fs: redocFS, content: "application/javascript; charset=utf-8"},
}

// assetHandler — handler раздачи зашитого JS (с Support Range для ETag/инкрементальной загрузки).
func assetHandler(name string) http.HandlerFunc {
	a, ok := assets[name]
	if !ok {
		return func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }
	}

	data, err := a.fs.ReadFile(a.file)
	if err != nil {
		return func(w http.ResponseWriter, r *http.Request) { http.Error(w, err.Error(), 500) }
	}

	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", a.content)
		// 7МБ JS кэшируется браузером: бинарник не меняется между запросами
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeContent(w, r, name, zeroTime, bytes.NewReader(data))
	}
}

var zeroTime = time.Unix(0, 0).UTC()
