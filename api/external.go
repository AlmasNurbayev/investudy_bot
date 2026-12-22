package apispec

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	title   = "Investudy API для внешних сервисов"
	refRoot = "#/components/"
	bearer  = "bearerAuth"
)

// External — спецификация для разработчиков сторонних сервисов: введение
// external.md, ручки, доступные по токену, и нужные им схемы.
//
// Собирается из вшитого контракта при старте cmd/api. Файла в репозитории нет
// намеренно: его пришлось бы пересобирать после каждой правки контракта, а
// забытая пересборка молча отдавала бы устаревшее описание.
func External() ([]byte, error) {
	return build(OpenAPI, externalIntro)
}

// build оставляет от контракта то, что доступно по токену. Работа идёт над
// деревом YAML, а не над структурами: порядок ключей и тексты остаются как в
// исходнике.
func build(spec, intro []byte) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(spec, &doc); err != nil {
		return nil, fmt.Errorf("разбор контракта: %w", err)
	}
	if len(doc.Content) != 1 {
		return nil, errors.New("контракт пуст")
	}

	root := doc.Content[0]
	info, paths, components := get(root, "info"), get(root, "paths"), get(root, "components")
	if info == nil || paths == nil || components == nil {
		return nil, errors.New("в контракте нет info, paths или components")
	}

	keepBearerPaths(paths, get(root, "security"))
	if len(paths.Content) == 0 {
		return nil, errors.New("по токену не доступна ни одна ручка")
	}

	pruneComponents(paths, components)

	set(info, "title", scalar(title))
	set(info, "description", &yaml.Node{
		Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.LiteralStyle, Value: string(intro),
	})

	// Адрес относительный: Swagger UI берёт свой, а в скачанный файл сайт
	// подставляет полный (web/src/pages/tokens/spec.ts).
	var tail yaml.Node
	if err := yaml.Unmarshal([]byte("servers: [{url: /}]\nsecurity: [{"+bearer+": []}]"), &tail); err != nil {
		return nil, err
	}
	servers := get(tail.Content[0], "servers")
	servers.Style, servers.Content[0].Style = 0, 0
	security := get(tail.Content[0], "security")
	security.Style, security.Content[0].Style = 0, 0

	set(root, "security", security)
	insertAfter(root, "info", "servers", servers)

	var out bytes.Buffer

	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}

	return out.Bytes(), enc.Close()
}

// keepBearerPaths убирает ручки, которые токен не принимает: у ручки
// действует её собственный security, а без него — общий.
func keepBearerPaths(paths, common *yaml.Node) {
	each(paths, func(_ string, item *yaml.Node) bool {
		operations := 0

		each(item, func(key string, op *yaml.Node) bool {
			if op.Kind != yaml.MappingNode {
				return true // parameters и описание пути
			}

			security := get(op, "security")
			if security == nil {
				security = common
			}
			if !accepts(security, bearer) {
				return false
			}

			each(op, func(key string, _ *yaml.Node) bool { return key != "security" })
			operations++

			return true
		})

		return operations > 0
	})
}

func accepts(security *yaml.Node, scheme string) bool {
	if security == nil {
		return false
	}

	for _, requirement := range security.Content {
		if get(requirement, scheme) != nil {
			return true
		}
	}

	return false
}

// pruneComponents оставляет только то, на что ссылаются ручки, — прямо или
// через другие схемы. Иначе в выдаче остались бы схемы админки.
func pruneComponents(paths, components *yaml.Node) {
	used := map[string]bool{}

	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			if ref := get(n, "$ref"); ref != nil && !used[ref.Value] {
				used[ref.Value] = true

				if group, name, ok := strings.Cut(strings.TrimPrefix(ref.Value, refRoot), "/"); ok {
					if target := get(get(components, group), name); target != nil {
						walk(target)
					}
				}
			}
		}

		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(paths)

	each(components, func(group string, items *yaml.Node) bool {
		each(items, func(name string, _ *yaml.Node) bool {
			if group == "securitySchemes" {
				return name == bearer
			}

			return used[refRoot+group+"/"+name]
		})

		return len(items.Content) > 0
	})
}

// each обходит пары словаря и оставляет те, для которых keep вернул true.
func each(m *yaml.Node, keep func(key string, value *yaml.Node) bool) {
	var kept []*yaml.Node
	for i := 0; i+1 < len(m.Content); i += 2 {
		if keep(m.Content[i].Value, m.Content[i+1]) {
			kept = append(kept, m.Content[i], m.Content[i+1])
		}
	}

	m.Content = kept
}

func get(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}

	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}

	return nil
}

func set(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}

	m.Content = append(m.Content, scalar(key), value)
}

func insertAfter(m *yaml.Node, after, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == after {
			rest := append([]*yaml.Node{scalar(key), value}, m.Content[i+2:]...)
			m.Content = append(m.Content[:i+2:i+2], rest...)

			return
		}
	}
}

func scalar(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}
