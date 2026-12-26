package ir

import (
	"strings"
	"unicode"
)


type Parser interface {
	Parse(raw []byte) (*Node, error)
}

const (
	RootKey    = "Config"
	RootGoName = "Config"
	RootKind   = KindObject
)

type Node struct {
	Key      string
	GoName   string
	TypeName string
	Kind     Kind
	Default  string
	Comment  string
	Required bool
	Secret   bool

	Elem     *Node
	Children []*Node
}

func (n *Node) FormatGoType(parentPrefix string) string {
	if n == nil || n.Kind == "" {
		return string(KindAny)
	}

	switch n.Kind {
	case KindObject:
		name := n.GoName
		if name == "" {
			name = "Item"
		}

		return parentPrefix + name + "Props"
	case KindSlice:
		if n.Elem == nil {
			return "[]any"
		}
		
		return "[]" + n.Elem.FormatGoType(parentPrefix+n.GoName)
	default:
		return string(n.Kind)
	}
}

var goInitialisms = map[string]struct{}{
	"api":   {},
	"db":    {},
	"dsn":   {},
	"http":  {},
	"https": {},
	"id":    {},
	"ip":    {},
	"json":  {},
	"sql":   {},
	"tcp":   {},
	"tls":   {},
	"udp":   {},
	"uri":   {},
	"url":   {},
}

// ASCII Text only, no emojis or special characters
func ToPascalCase(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '-' || r == '_' || r == '.' || unicode.IsSpace(r)
	})

	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}

		lower := strings.ToLower(part)
		if _, exists := goInitialisms[lower]; exists {
			b.WriteString(strings.ToUpper(lower))
		} else {
			b.WriteString(strings.ToUpper(lower[:1]))
			b.WriteString(lower[1:])
		}
	}

	return b.String()
}
