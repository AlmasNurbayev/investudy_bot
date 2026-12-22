package main

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Файл в репозитории собран из текущего контракта: забытый make generate
// отдал бы разработчикам сервисов устаревшее описание.
func TestExternalSpecIsFresh(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile("../../api/" + name)
		if err != nil {
			t.Fatal(err)
		}

		return b
	}

	want, err := build(read("openapi.yaml"), read("external.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, read("external.yaml")) {
		t.Error("api/external.yaml устарел: make generate")
	}
}

func TestBuild(t *testing.T) {
	const spec = `
openapi: 3.0.3
info: {title: T, version: 1.0.0, description: внутреннее}
security:
  - cookieAuth: []
  - bearerAuth: []
paths:
  /open:
    get:
      responses: {'200': {$ref: '#/components/responses/Open'}}
    post:
      security: [{cookieAuth: []}]
      responses: {'200': {$ref: '#/components/responses/Secret'}}
  /closed:
    get:
      security: [{cookieAuth: []}]
      responses: {'200': {$ref: '#/components/responses/Secret'}}
  /public:
    post:
      security: []
      responses: {'200': {description: ok}}
components:
  securitySchemes:
    cookieAuth: {type: apiKey}
    bearerAuth: {type: http}
  responses:
    Open: {content: {$ref: '#/components/schemas/Nested'}}
    Secret: {description: s}
  schemas:
    Nested: {properties: {self: {$ref: '#/components/schemas/Nested'}, leaf: {$ref: '#/components/schemas/Leaf'}}}
    Leaf: {type: string}
    Unused: {type: string}
`

	b, err := build([]byte(spec), []byte("Введение\n"))
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)

	for _, want := range []string{"/open:", "get:", "Open:", "Nested:", "Leaf:", "bearerAuth:", "Введение", "url: /"} {
		if !strings.Contains(out, want) {
			t.Errorf("нет %q:\n%s", want, out)
		}
	}
	for _, extra := range []string{"/closed", "/public", "post:", "Secret", "Unused", "cookieAuth", "внутреннее"} {
		if strings.Contains(out, extra) {
			t.Errorf("лишнее %q:\n%s", extra, out)
		}
	}

	if _, err = build([]byte(strings.ReplaceAll(spec, "  - bearerAuth: []\n", "")), nil); err == nil {
		t.Error("спецификация без единой ручки собралась")
	}

	for _, m := range regexp.MustCompile(`#/components/\w+/(\w+)`).FindAllStringSubmatch(out, -1) {
		if !strings.Contains(out, m[1]+":") {
			t.Errorf("ссылка в никуда: %s", m[0])
		}
	}
}
