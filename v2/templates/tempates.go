package templates

import (
	_ "embed"
	"go/format"
	"log"
	"strings"
	"text/template"
	"unicode"
)

type FileData struct {
	Pkg         string
	Name        string
	Description string
	Sequre      bool
	Execute     bool
	Type        string
}

//go:embed template.tmpl
var handler string

//go:embed template-sse.tmpl
var sse string

func GetRouteCode(pkg, name, description string, sequre bool, fileType string) string {

	if unicode.IsLower(rune(pkg[0])) {
		sequre = true
	}

	var code = handler
	if fileType == "sse" {
		code = sse
	}

	var result strings.Builder
	tmp, err := template.New("route").Parse(code)
	if err != nil {
		log.Fatal(err)
	}

	tmp.Execute(&result, FileData{pkg, name, description, sequre, false, fileType})

	formatted, err := format.Source([]byte(result.String()))
	if err != nil {
		return result.String()
	}

	return string(formatted)
}
