package tstree

// Проверка полного пайплайна на реальном типе пользователя (InvoiceType
// с вложенными анонимными структурами, ts-item, any, map, time.Time).

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

type InvoiceType struct {
	Check struct {
		ID                 string    `json:"id"`
		Manager            string    `json:"manager"`
		Signator           string    `json:"signator"`
		MainConstructor    string    `json:"mainConstructor"`
		ResponsibleManager any       `json:"responsibleManager"`
		DocumentType       any       `json:"documentType"`
		AccountNumber      string    `json:"accountNumber"`
		CreatedAt          time.Time `json:"createdAt"`
	} `json:"check"`
	Products []struct {
		AccountNumber string `json:"accountNumber"`
		Circulations  []struct {
			Id        string `json:"id"`
			OrderInfo struct {
				GenerationStatus string            `json:"generationStatus"`
				IsPrinted        bool              `json:"isPrinted"`
				Metadata         map[string]string `json:"metadata"`
				Print            map[string]string `json:"print"`
			} `json:"orderInfo"`
		} `json:"circulations"`
		CollectedKeys   struct{}          `json:"collectedKeys"`
		ID              string            `json:"id"`
		PrintPairs      map[string]string `json:"printPairs"`
		RegexFound      bool              `json:"regexFound"`
		Resource        string            `json:"resource"`
		SourcePairs     map[string]string `json:"sourcePairs"`
		State           string            `json:"state"`
		Template        struct {
			HistoryID  string `json:"historyId"`
			TemplateID string `json:"templateId"`
		} `json:"template"`
		TemplatePattern string            `json:"templatePattern"`
		UndefinedPairs  map[string]string `json:"undefinedPairs"`
		Unit            any               `json:"unit"`
		VendorCode      string            `json:"vendorCode"`
		UpdatedAt       string            `json:"updatedAt"`
	} `json:"products" ts-item:"Product"`
}

// — рендер, повторяющий mark-api/src/bin/tstree.ts —

func tsRenderInline(n Node) string {
	switch n.Kind {
	case KindRef:
		return n.Name
	case KindPrimitive:
		return n.Type
	case KindArray:
		return tsRenderInline(*n.Item) + "[]"
	case KindMap:
		return fmt.Sprintf("{ [key: %s]: %s }", n.Name, tsRenderInline(*n.Item))
	case KindUnion:
		parts := make([]string, len(n.Of))
		for i, v := range n.Of {
			parts[i] = tsRenderInline(v)
		}
		return strings.Join(parts, " | ")
	case KindObject:
		return tsRenderObjectInline(n)
	}
	return "unknown"
}

func tsRenderObjectInline(n Node) string {
	parts := make([]string, 0, len(n.Props))
	for k, v := range n.Props {
		opt := ""
		if n.Optional[k] {
			opt = "?"
		}
		parts = append(parts, fmt.Sprintf("%s%s: %s", k, opt, tsRenderInline(v)))
	}
	if len(parts) == 0 {
		return "Record<string, never>"
	}
	return "{ " + strings.Join(parts, "; ") + " }"
}

func tsRenderNamed(n Named) string {
	node := *n.Node
	if node.Kind == "" || node.Kind == KindObject {
		lines := make([]string, 0, len(node.Props))
		for k, v := range node.Props {
			opt := ""
			if node.Optional[k] {
				opt = "?"
			}
			lines = append(lines, fmt.Sprintf("\t%s%s: %s", k, opt, tsRenderInline(v)))
		}
		if len(lines) == 0 {
			lines = append(lines, "\t[k: string]: unknown")
		}
		return fmt.Sprintf("export interface %s {\n%s\n}", n.Name, strings.Join(lines, "\n"))
	}
	return fmt.Sprintf("export type %s = %s", n.Name, tsRenderInline(node))
}

func TestInvoiceTypeFullPipeline(t *testing.T) {
	reg := NewRegistry()

	sample := InvoiceType{}
	sample.Check.ID = "c1"
	sample.Check.CreatedAt = time.Now()
	sample.Check.ResponsibleManager = struct {
		Name string `json:"name"`
	}{Name: "Ivan"}
	sample.Check.DocumentType = "invoice"
	sample.Products = append(sample.Products, struct {
		AccountNumber string `json:"accountNumber"`
		Circulations  []struct {
			Id        string `json:"id"`
			OrderInfo struct {
				GenerationStatus string            `json:"generationStatus"`
				IsPrinted        bool              `json:"isPrinted"`
				Metadata         map[string]string `json:"metadata"`
				Print            map[string]string `json:"print"`
			} `json:"orderInfo"`
		} `json:"circulations"`
		CollectedKeys   struct{}          `json:"collectedKeys"`
		ID              string            `json:"id"`
		PrintPairs      map[string]string `json:"printPairs"`
		RegexFound      bool              `json:"regexFound"`
		Resource        string            `json:"resource"`
		SourcePairs     map[string]string `json:"sourcePairs"`
		State           string            `json:"state"`
		Template        struct {
			HistoryID  string `json:"historyId"`
			TemplateID string `json:"templateId"`
		} `json:"template"`
		TemplatePattern string            `json:"templatePattern"`
		UndefinedPairs  map[string]string `json:"undefinedPairs"`
		Unit            any               `json:"unit"`
		VendorCode      string            `json:"vendorCode"`
		UpdatedAt       string            `json:"updatedAt"`
	}{
		ID:     "p1",
		Unit:   "pcs",
		State:  "ready",
	})

	res := Build(reg, "InvoiceInput", "Invoice",
		reflect.TypeOf((*struct{})(nil)), // input не важен
		reflect.TypeOf(InvoiceType{}),
		nil, []any{sample})

	b, _ := json.MarshalIndent(res, "", "  ")
	t.Logf("ROOT TREE:\n%s", b)

	fmt.Println("\n=== named (то, что уедет на фронт) ===")
	for _, n := range reg.Named() {
		fmt.Println(tsRenderNamed(n))
		fmt.Println()
	}

	fmt.Println("=== root output (рендер renderInline) ===")
	fmt.Println("Invoice ->", tsRenderInline(res.Output))
}
