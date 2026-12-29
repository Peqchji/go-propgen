// Package ir defines the format-neutral tree that parsers produce and the
// generator consumes.
package ir

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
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

// TypePrefix returns the prefix for the names of types nested in n. Slice items
// have no name of their own, so they are called Item.
func (n *Node) TypePrefix(parentPrefix string) string {
	if n.GoName == "" {
		return parentPrefix + "Item"
	}

	return parentPrefix + n.GoName
}

func (n *Node) FormatGoType(parentPrefix string) string {
	if n == nil || n.Kind == "" {
		return string(KindAny)
	}

	switch n.Kind {
	case KindObject:
		return n.TypePrefix(parentPrefix) + "Props"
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

const unexportedPrefix = "X"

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

// splitWords also splits camelCase: "maxConns" is max+Conns, "HTTPServer" is HTTP+Server.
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
