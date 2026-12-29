package parser_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Peqchji/go-propgen/internal/ir"
	"github.com/Peqchji/go-propgen/internal/parser"
)

func parse(t *testing.T, src string) *ir.Node {
	t.Helper()
	root, err := parser.NewYAMLParser().Parse([]byte(src))
	require.NoError(t, err)

	return root
}

func child(t *testing.T, n *ir.Node, key string) *ir.Node {
	t.Helper()
	for _, c := range n.Children {
		if c.Key == key {
			return c
		}
	}
	require.Failf(t, "missing child", "key %q", key)

	return nil
}

func TestParse_Scalars(t *testing.T) {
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
		{"infinite float is normalized", ".inf", ir.KindFloat, "+Inf"},
		{"bool", "true", ir.KindBool, "true"},
		{"duration", "5s", ir.KindDuration, "5s"},
		{"quoted duration stays string", `"5s"`, ir.KindString, "5s"},
		{"date stays string", "2024-01-02", ir.KindString, "2024-01-02"},
		{"null", "", ir.KindString, ""},
		{"list", "[a, b]", ir.KindSlice, "a,b"},
		{"list item with comma", "['x,y', z]", ir.KindSlice, `["x,y","z"]`},
		{"list item with spaces", "[' x', z]", ir.KindSlice, `[" x","z"]`},
		{"list with empty item", "['']", ir.KindSlice, `[""]`},
		{"list starting with bracket", "['[a]']", ir.KindSlice, `["[a]"]`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := child(t, parse(t, "key: "+tc.value+"\n"), "key")
			assert.Equal(t, tc.kind, got.Kind)
			assert.Equal(t, tc.def, got.Default)
		})
	}
}

func TestParse_CommentDirectives(t *testing.T) {
	root := parse(t, `
# Primary DB @required, @secret
dsn: x
port: 1 # listen port
# @secret
credentials:
  user: u
  keys:
    - value: k
`)

	dsn := child(t, root, "dsn")
	assert.True(t, dsn.Required)
	assert.True(t, dsn.Secret)

	port := child(t, root, "port")
	assert.Equal(t, "listen port", port.Comment)
	assert.False(t, port.Secret)

	credentials := child(t, root, "credentials")
	assert.True(t, child(t, credentials, "user").Secret, "secret covers nested values")
	assert.True(t, child(t, child(t, credentials, "keys").Elem, "value").Secret)
}

func TestParse_Aliases(t *testing.T) {
	root := parse(t, `
base: &base
  host: a
  port: 1
other: &other
  port: 2
  tls: true
alias: *base
merged:
  <<: *base
  host: b
list:
  <<: [*base, *other]
`)

	assert.Equal(t, "a", child(t, child(t, root, "alias"), "host").Default)

	merged := child(t, root, "merged")
	assert.Len(t, merged.Children, 2)
	assert.Equal(t, "b", child(t, merged, "host").Default, "own key wins")
	assert.Equal(t, "1", child(t, merged, "port").Default)

	list := child(t, root, "list")
	assert.Len(t, list.Children, 3)
	assert.Equal(t, "1", child(t, list, "port").Default, "earlier merge wins")
}

func TestParse_Empty(t *testing.T) {
	for _, src := range []string{"", "# only a comment\n", "null\n"} {
		assert.Empty(t, parse(t, src).Children)
	}
}

func TestParse_Errors(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		message string
	}{
		{"list root", "- a\n", "expected object root, got a list"},
		{"scalar root", "a\n", "expected object root, got a scalar"},
		{"key without a Go name", "'**': 1\n", `key "**"`},
		{"alias containing itself", "a: &a\n  b: *a\n", "contains itself"},
		{"merge containing itself", "a: &a\n  <<: *a\n", "contains itself"},
		{"duplicate key", "a: 1\na: 2\n", "already defined"},
		{"int out of range", "a: 18446744073709551615\n", "out of range"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parser.NewYAMLParser().Parse([]byte(tc.src))
			assert.ErrorContains(t, err, tc.message)
		})
	}

	_, err := parser.NewYAMLParser().Parse([]byte("- a\n"))
	assert.ErrorIs(t, err, parser.ErrExpectedObjectRoot)
}
