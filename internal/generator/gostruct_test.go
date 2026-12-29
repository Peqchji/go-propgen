package generator_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Peqchji/go-propgen/internal/generator"
	"github.com/Peqchji/go-propgen/internal/ir"
)

func generate(children ...*ir.Node) (string, error) {
	root := &ir.Node{GoName: ir.RootGoName, Kind: ir.RootKind, Children: children}
	src, err := generator.GenerateGo(root, "appconfig", "github.com/Peqchji/go-propgen")

	return string(src), err
}

func requireCompiles(t *testing.T, src string) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "config_gen.go", src, parser.AllErrors)
	require.NoError(t, err)

	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	_, err = conf.Check("appconfig", fset, []*ast.File{file}, nil)
	require.NoError(t, err, src)
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func object(key, goName string, children ...*ir.Node) *ir.Node {
	return &ir.Node{Key: key, GoName: goName, Kind: ir.KindObject, Children: children}
}

func TestGenerateGo_File(t *testing.T) {
	src, err := generate(
		object("server", "Server",
			&ir.Node{Key: "port", GoName: "Port", Kind: ir.KindInt, Default: "8080", Comment: "HTTP listen port"},
			&ir.Node{Key: "read-timeout", GoName: "ReadTimeout", Kind: ir.KindDuration, Default: "5s"},
			&ir.Node{Key: "upstreams", GoName: "Upstreams", Kind: ir.KindSlice, Elem: object("", "",
				&ir.Node{Key: "host", GoName: "Host", Kind: ir.KindString},
			)},
		),
		object("client", "Client", &ir.Node{Key: "port", GoName: "Port", Kind: ir.KindInt}),
	)
	require.NoError(t, err)
	requireCompiles(t, src)

	for _, want := range []string{
		"package appconfig",
		"type Config struct",
		"type ServerProps struct",
		"type ServerUpstreamsItemProps struct",
		"// HTTP listen port",
		"ReadTimeout time.Duration `cfg:\"read-timeout\" default:\"5s\"`",
		"Upstreams []ServerUpstreamsItemProps `cfg:\"upstreams\"`",
		"func Load(opts ...propgen.Option) (*Config, error)",
	} {
		assert.Contains(t, collapseSpaces(src), want)
	}
}

func TestGenerateGo_Field(t *testing.T) {
	tests := []struct {
		name string
		node ir.Node
		want string
	}{
		{"no default", ir.Node{}, "A string `cfg:\"a\"`"},
		{"default", ir.Node{Default: "x"}, "A string `cfg:\"a\" default:\"x\"`"},
		{"required omits default", ir.Node{Default: "x", Required: true}, "A string `cfg:\"a\" required:\"true\"`"},
		{"secret omits default", ir.Node{Default: "x", Secret: true}, "A string `cfg:\"a\" secret:\"true\"`"},
		{"list without item type", ir.Node{Kind: ir.KindSlice}, "A []any `cfg:\"a\"`"},
		{"quotes", ir.Node{Default: `say "hi"`}, "A string `cfg:\"a\" default:\"say \\\"hi\\\"\"`"},
		{"backslash", ir.Node{Default: `C:\new`}, "A string `cfg:\"a\" default:\"C:\\\\new\"`"},
		{"newline", ir.Node{Default: "x\ny"}, "A string `cfg:\"a\" default:\"x\\ny\"`"},
		{"backtick", ir.Node{Default: "x`y"}, `A string "cfg:\"a\" default:\"x` + "`" + `y\""`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.node.Key, tc.node.GoName = "a", "A"
			if tc.node.Kind == "" {
				tc.node.Kind = ir.KindString
			}
			src, err := generate(&tc.node)
			require.NoError(t, err)
			assert.Contains(t, collapseSpaces(src), tc.want)
		})
	}
}

func TestGenerateGo_TimeImport(t *testing.T) {
	text := &ir.Node{Key: "a", GoName: "A", Kind: ir.KindString}
	duration := &ir.Node{Key: "a", GoName: "A", Kind: ir.KindDuration}
	list := func(elem *ir.Node) *ir.Node {
		return &ir.Node{Key: "l", GoName: "L", Kind: ir.KindSlice, Elem: elem}
	}

	tests := []struct {
		name string
		node *ir.Node
		want bool
	}{
		{"unused", text, false},
		{"field", duration, true},
		{"nested field", object("o", "O", duration), true},
		{"list", list(duration), true},
		{"nested list", list(list(duration)), true},
		{"list of objects", list(object("", "", duration)), true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src, err := generate(tc.node)
			require.NoError(t, err)
			assert.Equal(t, tc.want, strings.Contains(src, `"time"`))
		})
	}
}

func TestGenerateGo_NameCollisions(t *testing.T) {
	tests := []struct {
		name  string
		nodes []*ir.Node
		want  string
	}{
		{
			name:  "struct",
			nodes: []*ir.Node{object("server", "Server", object("tls", "TLS")), object("server-tls", "ServerTLS")},
			want:  `keys "server.tls" and "server-tls" both generate the struct ServerTLSProps`,
		},
		{
			name:  "field",
			nodes: []*ir.Node{object("db", "DB", object("max-conns", "MaxConns"), object("max_conns", "MaxConns"))},
			want:  `keys "db.max-conns" and "db.max_conns" both generate the field MaxConns`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := generate(tc.nodes...)
			assert.ErrorContains(t, err, tc.want)
		})
	}
}

func TestGenerateGo_InvalidInput(t *testing.T) {
	tests := []struct {
		name string
		root *ir.Node
		pkg  string
		want string
	}{
		{"nil root", nil, "appconfig", "root node is nil"},
		{"package name", object("", "Config"), "not valid", "format generated source"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := generator.GenerateGo(tc.root, tc.pkg, "github.com/Peqchji/go-propgen")
			assert.ErrorContains(t, err, tc.want)
		})
	}
}
