package generator_test

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Peqchji/go-propgen/internal/generator"
	"github.com/Peqchji/go-propgen/internal/ir"
)

const (
	testPkgName       = "appconfig"
	testRuntimeImport = "github.com/Peqchji/go-propgen"
	singleSpace       = " "
)

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), singleSpace)
}

func TestGenerateGo_NestedAndSlicesWithDuration(t *testing.T) {
	root := &ir.Node{
		GoName: ir.RootGoName,
		Kind:   ir.RootKind,
		Children: []*ir.Node{
			{
				Key:    "server",
				GoName: "Server",
				Kind:   ir.KindObject,
				Children: []*ir.Node{
					{
						Key:     "port",
						GoName:  "Port",
						Kind:    ir.KindInt,
						Default: "8080",
						Comment: "HTTP listen port",
					},
					{
						Key:     "read-timeout",
						GoName:  "ReadTimeout",
						Kind:    ir.KindDuration,
						Default: "5s",
					},
					{
						Key:    "upstreams",
						GoName: "Upstreams",
						Kind:   ir.KindSlice,
						Elem: &ir.Node{
							Kind: ir.KindObject,
							Children: []*ir.Node{
								{Key: "host", GoName: "Host", Kind: ir.KindString},
								{Key: "api_key", GoName: "APIKey", Kind: ir.KindString, Required: true, Secret: true},
							},
						},
					},
				},
			},
		},
	}

	src, err := generator.GenerateGo(root, testPkgName, testRuntimeImport)
	require.NoError(t, err)

	fset := token.NewFileSet()
	_, parseErr := parser.ParseFile(fset, "", src, parser.AllErrors)
	require.NoError(t, parseErr)

	normalized := collapseSpaces(string(src))

	assert.Contains(t, normalized, "package appconfig")
	assert.Contains(t, normalized, `"time"`)
	assert.Contains(t, normalized, `"github.com/Peqchji/go-propgen"`)
	assert.Contains(t, normalized, "type Config struct")
	assert.Contains(t, normalized, "type ServerProps struct")
	assert.Contains(t, normalized, "type ServerUpstreamsItemProps struct")
	assert.Contains(t, normalized, "// HTTP listen port")
	assert.Contains(t, normalized, `ReadTimeout time.Duration `+"`"+`cfg:"read-timeout" default:"5s"`+"`")
	assert.Contains(t, normalized, `Upstreams []ServerUpstreamsItemProps `+"`"+`cfg:"upstreams"`+"`")
	assert.Contains(t, normalized, `APIKey string `+"`"+`cfg:"api_key" required:"true" secret:"true"`+"`")
	assert.Contains(t, normalized, "func Load(opts ...propgen.Option) (*Config, error)")

	t.Logf("Generated Go source:\n%s\n", src)
}
