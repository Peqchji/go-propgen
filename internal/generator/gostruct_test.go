package generator_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"reflect"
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

// runtimeStub declares the parts of the runtime package generated code uses.
const runtimeStub = `package propgen

type Option func()

func Load[T any](opts ...Option) (*T, error) { return nil, nil }
`

type stubImporter struct {
	runtime *types.Package
	std     types.Importer
}

func (i stubImporter) Import(path string) (*types.Package, error) {
	if path == testRuntimeImport {
		return i.runtime, nil
	}

	return i.std.Import(path)
}

// typeCheck fails the test if src doesn't compile, and returns its package.
func typeCheck(t *testing.T, src []byte) *types.Package {
	t.Helper()
	fset := token.NewFileSet()

	stubFile, err := parser.ParseFile(fset, "stub.go", runtimeStub, 0)
	require.NoError(t, err)
	stub, err := new(types.Config).Check(testRuntimeImport, fset, []*ast.File{stubFile}, nil)
	require.NoError(t, err)

	file, err := parser.ParseFile(fset, "config_gen.go", src, parser.AllErrors)
	require.NoError(t, err)
	conf := types.Config{Importer: stubImporter{stub, importer.ForCompiler(fset, "source", nil)}}
	pkg, err := conf.Check(testPkgName, fset, []*ast.File{file}, nil)
	require.NoError(t, err, "generated source:\n%s", src)

	return pkg
}

func rootWith(children ...*ir.Node) *ir.Node {
	return &ir.Node{GoName: ir.RootGoName, Kind: ir.RootKind, Children: children}
}

// generateTag generates a config with one field and returns that field's tag.
func generateTag(t *testing.T, field *ir.Node) reflect.StructTag {
	t.Helper()
	src, err := generator.GenerateGo(rootWith(field), testPkgName, testRuntimeImport)
	require.NoError(t, err)

	config := typeCheck(t, src).Scope().Lookup(ir.RootGoName).Type().Underlying().(*types.Struct)
	require.Equal(t, 1, config.NumFields())

	return reflect.StructTag(config.Tag(0))
}

func TestGenerateGo_DefaultsSurviveTagEncoding(t *testing.T) {
	for _, def := range []string{`say "hi" now`, `C:\new`, "x`y", "l1\nl2\n", `["x,y","z"]`, "\u540d"} {
		t.Run(def, func(t *testing.T) {
			tag := generateTag(t, &ir.Node{Key: "a`b", GoName: "A", Kind: ir.KindString, Default: def})
			assert.Equal(t, def, tag.Get("default"))
			assert.Equal(t, "a`b", tag.Get("cfg"))
		})
	}
}

func TestGenerateGo_OmitsDefaultOfSecretAndRequired(t *testing.T) {
	for name, node := range map[string]*ir.Node{
		"secret":   {Key: "a", GoName: "A", Kind: ir.KindString, Default: "hunter2", Secret: true},
		"required": {Key: "a", GoName: "A", Kind: ir.KindString, Default: "hunter2", Required: true},
	} {
		t.Run(name, func(t *testing.T) {
			tag := generateTag(t, node)
			assert.NotContains(t, string(tag), "hunter2")
			assert.Equal(t, "true", tag.Get(name))
		})
	}
}

func TestGenerateGo_RejectsNameCollisions(t *testing.T) {
	leaf := func(key, goName string) *ir.Node {
		return &ir.Node{Key: key, GoName: goName, Kind: ir.KindInt}
	}
	object := func(key, goName string, children ...*ir.Node) *ir.Node {
		return &ir.Node{Key: key, GoName: goName, Kind: ir.KindObject, Children: children}
	}

	t.Run("struct", func(t *testing.T) {
		root := rootWith(
			object("server", "Server", object("tls", "TLS", leaf("a", "A"))),
			object("server-tls", "ServerTLS", leaf("b", "B")),
		)
		_, err := generator.GenerateGo(root, testPkgName, testRuntimeImport)
		require.ErrorContains(t, err, "ServerTLSProps")
		assert.ErrorContains(t, err, `"server.tls"`)
		assert.ErrorContains(t, err, `"server-tls"`)
	})

	t.Run("field", func(t *testing.T) {
		root := rootWith(object("server", "Server",
			leaf("read-timeout", "ReadTimeout"), leaf("read_timeout", "ReadTimeout")))
		_, err := generator.GenerateGo(root, testPkgName, testRuntimeImport)
		require.ErrorContains(t, err, `"server.read-timeout"`)
		assert.ErrorContains(t, err, `"server.read_timeout"`)
	})

	t.Run("same name in different structs is fine", func(t *testing.T) {
		root := rootWith(object("a", "A", leaf("x", "X")), object("b", "B", leaf("x", "X")))
		src, err := generator.GenerateGo(root, testPkgName, testRuntimeImport)
		require.NoError(t, err)
		typeCheck(t, src)
	})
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

	typeCheck(t, src)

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
