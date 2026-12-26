package ir_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Peqchji/go-propgen/internal/ir"
)

func TestToPascalCase(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"should convert initialisms to uppercase", "dsn", "DSN"},
		{"should convert snake case to pascal case", "my_key", "MyKey"},
		{"should convert snake case with initialisms to pascal case", "database_url ", "DatabaseURL"},
		{"should convert kebab case to pascal case", "read-timeout", "ReadTimeout"},
		{"should convert kebab case with initialisms to pascal case", "my-db-connection", "MyDBConnection"},
		{"should convert dot notation to pascal case", "my.key", "MyKey"},
		{"should convert dot notation with initialisms to pascal case", "my. url.host", "MyURLHost"},
		{"should ignore empty parts", "my. .connection", "MyConnection"},
		{"should return empty string for empty input", "", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := ir.ToPascalCase(tc.input)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestFormatGoType(t *testing.T) {
	tests := []struct {
		name     string
		prefix   string
		node     *ir.Node
		expected string
	}{
		{
			name:     "should format scalar int",
			node:     &ir.Node{GoName: "Port", Kind: ir.KindInt},
			expected: "int",
		},
		{
			name:     "should format nested object with prefix",
			prefix:   "Server",
			node:     &ir.Node{GoName: "TLS", Kind: ir.KindObject},
			expected: "ServerTLSProps",
		},
		{
			name:     "should fallback empty slice to []any",
			node:     &ir.Node{GoName: "Tags", Kind: ir.KindSlice, Elem: nil},
			expected: "[]any",
		},
		{
			name: "should format 2D slice of ints",
			node: &ir.Node{
				GoName: "Matrix",
				Kind:   ir.KindSlice,
				Elem:   &ir.Node{Kind: ir.KindSlice, Elem: &ir.Node{Kind: ir.KindInt}},
			},
			expected: "[][]int",
		},
		{
			name:   "should format slice of objects with ItemProps suffix",
			prefix: "Server",
			node: &ir.Node{
				GoName: "Upstreams",
				Kind:   ir.KindSlice,
				Elem:   &ir.Node{Kind: ir.KindObject},
			},
			expected: "[]ServerUpstreamsItemProps",
		},
		{
			name:     "should safely return any for nil node",
			node:     nil,
			expected: "any",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.node.FormatGoType(tc.prefix)
			assert.Equal(t, tc.expected, got)
		})
	}
}
