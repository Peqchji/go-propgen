package ir

import (
	"strings"
	"unicode"
	"unicode/utf8"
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

// unexportedPrefix makes a name exported when it doesn't start with an upper
// case letter, such as one that starts with a digit.
const unexportedPrefix = "X"

// ToPascalCase turns a config key into an exported Go identifier. It returns
// "" if the key has no letters or digits.
func ToPascalCase(s string) string {
	var b strings.Builder
	for _, word := range splitWords(s) {
		lower := strings.ToLower(word)
		if _, exists := goInitialisms[lower]; exists {
			b.WriteString(strings.ToUpper(lower))
			continue
		}

		first, size := utf8.DecodeRuneInString(lower)
		b.WriteRune(unicode.ToUpper(first))
		b.WriteString(lower[size:])
	}

	name := b.String()
	if first, _ := utf8.DecodeRuneInString(name); name != "" && !unicode.IsUpper(first) {
		return unexportedPrefix + name
	}

	return name
}

// splitWords splits on everything that can't be part of a Go identifier and
// on camelCase boundaries: "maxConns" is max+Conns, "HTTPServer" is HTTP+Server.
func splitWords(s string) []string {
	var words []string

	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		runes := []rune(part)
		start := 0
		for i := 1; i < len(runes); i++ {
			if !unicode.IsUpper(runes[i]) {
				continue
			}
			endsAcronym := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if !unicode.IsUpper(runes[i-1]) || endsAcronym {
				words = append(words, string(runes[start:i]))
				start = i
			}
		}
		words = append(words, string(runes[start:]))
	}

	return words
}
