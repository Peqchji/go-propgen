package parser_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Peqchji/go-propgen/internal/ir"
	"github.com/Peqchji/go-propgen/internal/parser"
)

// find returns the node at a dotted path, looking through list items.
func find(t *testing.T, node *ir.Node, path string) *ir.Node {
	t.Helper()
	for _, key := range strings.Split(path, ".") {
		if node.Elem != nil {
			node = node.Elem
		}
		var matches []*ir.Node
		for _, c := range node.Children {
			if c.Key == key {
				matches = append(matches, c)
			}
		}
		require.Len(t, matches, 1, "key %q of path %q", key, path)
		node = matches[0]
	}

	return node
}

func TestParseYAML_Values(t *testing.T) {
	tests := []struct {
		name  string
		value string
		kind  ir.Kind
		def   string
	}{
		{"int", "8080", ir.KindInt, "8080"},
		{"hex int is normalized", "0x1F", ir.KindInt, "31"},
		{"underscored int is normalized", "1_000", ir.KindInt, "1000"},
		{"octal int is normalized", "0o600", ir.KindInt, "384"},
		{"float", "2.50", ir.KindFloat, "2.50"},
		{"float that Go rejects is normalized", "1__2.5", ir.KindFloat, "12.5"},
		{"infinite float is normalized", ".inf", ir.KindFloat, "+Inf"},
		{"bool", "true", ir.KindBool, "true"},
		{"duration", "5s", ir.KindDuration, "5s"},
		{"double-quoted duration stays string", `"5s"`, ir.KindString, "5s"},
		{"single-quoted duration stays string", "'5s'", ir.KindString, "5s"},
		{"tagged zero stays string", "!!str 0", ir.KindString, "0"},
		{"date stays string", "2024-01-02", ir.KindString, "2024-01-02"},
		{"null", "", ir.KindString, ""},
		{"list", "[a, b]", ir.KindSlice, "a,b"},
		{"empty list", "[]", ir.KindSlice, ""},
		{"mixed list has no default", "[1, a]", ir.KindSlice, ""},
		{"list item with comma", "['x,y', z]", ir.KindSlice, `["x,y","z"]`},
		{"list item with spaces", "[' x', z]", ir.KindSlice, `[" x","z"]`},
		{"list with empty item", "['']", ir.KindSlice, `[""]`},
		{"list starting with bracket", "['[a]']", ir.KindSlice, `["[a]"]`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root, err := parser.ParseYAML([]byte("key: " + tc.value + "\n"))
			require.NoError(t, err)
			got := find(t, root, "key")
			assert.Equal(t, tc.kind, got.Kind)
			assert.Equal(t, tc.def, got.Default)
		})
	}
}

func TestParseYAML_Comments(t *testing.T) {
	root, err := parser.ParseYAML([]byte(`
# Primary DB @required @secret
dsn: x
port: 1 # listen port
# first
#
# second
multiline: x
# @secret
credentials:
  user: u
  keys:
    - value: k
`))
	require.NoError(t, err)

	tests := []struct {
		path     string
		comment  string
		required bool
		secret   bool
	}{
		{"dsn", "Primary DB", true, true},
		{"port", "listen port", false, false},
		{"multiline", "first second", false, false},
		{"credentials", "", false, true},
		{"credentials.user", "", false, true},
		{"credentials.keys.value", "", false, true},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			got := find(t, root, tc.path)
			assert.Equal(t, tc.comment, got.Comment)
			assert.Equal(t, tc.required, got.Required)
			assert.Equal(t, tc.secret, got.Secret)
		})
	}
}

func TestParseYAML_Aliases(t *testing.T) {
	root, err := parser.ParseYAML([]byte(`
base: &base {host: a, port: 1}
other: &other {port: 2, tls: true}
alias: *base
merged:
  <<: *base
  host: b
list:
  <<: [*base, *other]
`))
	require.NoError(t, err)

	tests := []struct {
		name string
		path string
		want string
	}{
		{"alias", "alias.host", "a"},
		{"own key wins over merged", "merged.host", "b"},
		{"merged key", "merged.port", "1"},
		{"earlier merge wins", "list.port", "1"},
		{"later merge adds keys", "list.tls", "true"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, find(t, root, tc.path).Default)
		})
	}
}

func TestParseYAML_MergedItemTypes(t *testing.T) {
	tests := []struct {
		name  string
		items string
		want  string
	}{
		{"same", "[{v: 1}, {v: 2}]", "int"},
		{"int and float", "[{v: 1}, {v: 1.5}]", "float64"},
		{"object and scalar", "[{v: {a: 1}}, {v: x}]", "any"},
		{"scalar and object", "[{v: x}, {v: {a: 1}}]", "any"},
		{"list and scalar", "[{v: [1]}, {v: x}]", "any"},
		{"scalar and list", "[{v: x}, {v: [1]}]", "any"},
		{"lists", "[{v: [1]}, {v: [1.5]}]", "[]float64"},
		{"empty list and list", "[{v: []}, {v: [x]}]", "[]string"},
		{"list and empty list", "[{v: [x]}, {v: []}]", "[]string"},
		{"key only in later items", "[{a: 1}, {v: 1}, {v: 1.5}]", "float64"},
		{"key after a new key", "[{v: 1}, {new: 1, v: 1.5}]", "float64"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root, err := parser.ParseYAML([]byte("up: " + tc.items + "\n"))
			require.NoError(t, err)
			assert.Equal(t, tc.want, find(t, root, "up.v").FormatGoType(""))
		})
	}
}

func TestParseYAML_MergedItemComments(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		path     string
		comment  string
		required bool
		secret   bool
	}{
		{"on first item", "up:\n  - # note @required @secret\n    v: 1\n  - v: 1\n", "up.v", "note", true, true},
		{"on second item", "up:\n  - v: 1\n  - # note @required @secret\n    v: 1\n", "up.v", "note", true, true},
		{"first comment wins", "up:\n  - v: 1 # one\n  - v: 1 # two\n", "up.v", "one", false, false},
		{"secret covers keys of later items", "up:\n  - # @secret\n    v: {a: 1}\n  - v: {b: 1}\n", "up.v.b", "", false, true},
		{"secret covers keys of earlier items", "up:\n  - v: {b: 1}\n  - # @secret\n    v: {a: 1}\n", "up.v.b", "", false, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root, err := parser.ParseYAML([]byte(tc.src))
			require.NoError(t, err)
			got := find(t, root, tc.path)
			assert.Equal(t, tc.comment, got.Comment)
			assert.Equal(t, tc.required, got.Required)
			assert.Equal(t, tc.secret, got.Secret)
		})
	}
}

func TestParseYAML_Empty(t *testing.T) {
	for _, src := range []string{"", "# only a comment\n", "null\n"} {
		t.Run(src, func(t *testing.T) {
			root, err := parser.ParseYAML([]byte(src))
			require.NoError(t, err)
			assert.Empty(t, root.Children)
		})
	}
}

func TestParseYAML_Errors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"invalid syntax", "a: [\n", "yaml unmarshal"},
		{"list root", "- a\n", "expected object root, got a list"},
		{"scalar root", "a\n", "expected object root, got a scalar"},
		{"key without a Go name", "'**': 1\n", `key "**"`},
		{"invalid nested key", "a: {'**': 1}\n", `key "a": key "**"`},
		{"invalid key in list item", "a: [{'**': 1}]\n", `key "a": key "**"`},
		{"alias containing itself", "a: &a\n  b: *a\n", "contains itself"},
		{"merge containing itself", "a: &a\n  <<: *a\n", "contains itself"},
		{"duplicate key", "a: 1\na: 2\n", "already defined"},
		{"int out of range", "a: 18446744073709551615\n", "out of range"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parser.ParseYAML([]byte(tc.src))
			assert.ErrorContains(t, err, tc.want)
		})
	}
}
