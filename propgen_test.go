package propgen_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Peqchji/go-propgen"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "application.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func setEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for key, val := range env {
		t.Setenv(key, val)
	}
}

func TestLoad_Precedence(t *testing.T) {
	type config struct {
		Server struct {
			MaxConns int `cfg:"max-conns" default:"1"`
		} `cfg:"server"`
	}

	tests := []struct {
		name  string
		files []string
		env   map[string]string
		want  int
	}{
		{"default", nil, nil, 1},
		{"null keeps default", []string{"server:\n  max-conns:\n"}, nil, 1},
		{"file", []string{"server:\n  max-conns: 2\n"}, nil, 2},
		{"later file", []string{"server:\n  max-conns: 2\n", "server:\n  max-conns: 3\n"}, nil, 3},
		{"env", []string{"server:\n  max-conns: 2\n"}, map[string]string{"TEST_SERVER_MAX_CONNS": "4"}, 4},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setEnv(t, tc.env)
			var paths []string
			for _, content := range tc.files {
				paths = append(paths, writeFile(t, content))
			}
			cfg, err := propgen.Load[config](propgen.WithEnvPrefix("test"), propgen.WithFiles(paths...))
			require.NoError(t, err)
			assert.Equal(t, tc.want, cfg.Server.MaxConns)
		})
	}
}

func TestLoad_Values(t *testing.T) {
	type name string
	type config struct {
		String    string          `cfg:"string"`
		Bool      bool            `cfg:"bool"`
		Float     float64         `cfg:"float"`
		Duration  time.Duration   `cfg:"duration"`
		Strings   []string        `cfg:"strings"`
		Named     []name          `cfg:"named"`
		Ints      []int           `cfg:"ints"`
		Durations []time.Duration `cfg:"durations"`
		Any       []any           `cfg:"any"`
		Matrix    [][]int         `cfg:"matrix"`
	}

	tests := []struct {
		name string
		yaml string
		env  map[string]string
		want config
	}{
		{"string", "string: x", nil, config{String: "x"}},
		{"null string", "string:", nil, config{}},
		{"date keeps its text", "string: 2024-01-02", nil, config{String: "2024-01-02"}},
		{"list for a string", "string: [a, b]", nil, config{String: "a,b"}},
		{"bool", "bool: true", nil, config{Bool: true}},
		{"float", "float: 1.5", nil, config{Float: 1.5}},
		{"duration", "duration: 7s", nil, config{Duration: 7 * time.Second}},
		{"list item with comma", "strings: ['x,y', z]", nil, config{Strings: []string{"x,y", "z"}}},
		{"null list item", "strings: [~, a]", nil, config{Strings: []string{"", "a"}}},
		{"empty list", "strings: []", nil, config{Strings: []string{}}},
		{"empty list from env", "strings: [a]", map[string]string{"APP_STRINGS": ""}, config{Strings: []string{}}},
		{"null list", "strings:", nil, config{}},
		{"named strings", "named: [n]", nil, config{Named: []name{"n"}}},
		{"ints", "ints: [10, 9]", nil, config{Ints: []int{10, 9}}},
		{"durations", "durations: [1s]", nil, config{Durations: []time.Duration{time.Second}}},
		{"mixed list", "any: [1, a]", nil, config{Any: []any{1, "a"}}},
		{"nested list", "matrix: [[1, 2], [3]]", nil, config{Matrix: [][]int{{1, 2}, {3}}}},
		{"list from env", "", map[string]string{"APP_INTS": "4, 5"}, config{Ints: []int{4, 5}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setEnv(t, tc.env)
			cfg, err := propgen.Load[config](propgen.WithFiles(writeFile(t, tc.yaml)))
			require.NoError(t, err)
			assert.Equal(t, tc.want, *cfg)
		})
	}
}

func TestLoad_FieldNames(t *testing.T) {
	type config struct {
		hidden   string
		Skipped  string `cfg:"-"`
		Untagged string
		Nested   struct {
			A string `cfg:"a"`
		} `cfg:"nested"`
		Last string `cfg:"last"`
	}

	cfg, err := propgen.Load[config](propgen.WithFiles(writeFile(t,
		"{hidden: x, skipped: x, '-': x, untagged: a, last: b}")))
	require.NoError(t, err)
	assert.Equal(t, config{hidden: "", Untagged: "a", Last: "b"}, *cfg)
}

func TestBind_Prefix(t *testing.T) {
	type server struct {
		Host string `cfg:"host"`
		Port int    `cfg:"port"`
	}

	t.Setenv("SERVER_PORT", "2")
	loader, err := propgen.NewLoader("", writeFile(t, "server: {host: a, port: 1}"))
	require.NoError(t, err)
	got, err := propgen.Bind[server](loader, "server")
	require.NoError(t, err)
	assert.Equal(t, server{Host: "a", Port: 2}, *got)
}

func TestLoad_ListDefaults(t *testing.T) {
	type config struct {
		Commas  []string `cfg:"commas" default:"a, b"`
		JSON    []string `cfg:"json" default:"[\"x,y\",\"z\"]"`
		Bracket []string `cfg:"bracket" default:"[::1],b"`
		String  string   `cfg:"string" default:"[\"x\"]"`
	}

	cfg, err := propgen.Load[config](propgen.WithFiles())
	require.NoError(t, err)
	assert.Equal(t, config{
		Commas:  []string{"a", "b"},
		JSON:    []string{"x,y", "z"},
		Bracket: []string{"[::1]", "b"},
		String:  `["x"]`,
	}, *cfg)
}

type strictConfig struct {
	DSN      string        `cfg:"dsn" required:"true" default:"ignored"`
	Tiny     int8          `cfg:"tiny"`
	Bool     bool          `cfg:"bool"`
	Float    float64       `cfg:"float"`
	Duration time.Duration `cfg:"duration"`
	Ints     []int         `cfg:"ints"`
	PIN      int           `cfg:"pin" secret:"true"`
	Uint     uint          `cfg:"uint"`
	Stringer fmt.Stringer  `cfg:"stringer"`
	Pool     pool          `cfg:"pool"`
}

func (c *strictConfig) Validate() error {
	if c.DSN == "bad" {
		return errors.New("bad dsn")
	}

	return nil
}

type pool struct {
	Max int `cfg:"max"`
}

func (p *pool) Validate() error {
	if p.Max < 0 {
		return errors.New("negative max")
	}

	return nil
}

func TestLoad_Errors(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{"missing required", "tiny: 1", `missing required "dsn" (or env APP_DSN)`},
		{"null required", "dsn:", `missing required "dsn"`},
		{"empty required", `dsn: ""`, `missing required "dsn"`},
		{"out of range", "{dsn: x, tiny: 300}", "out of range"},
		{"invalid int", "{dsn: x, tiny: 1a}", `invalid "tiny"`},
		{"invalid bool", "{dsn: x, bool: y1}", `invalid "bool"`},
		{"invalid float", "{dsn: x, float: y}", `invalid "float"`},
		{"invalid duration", "{dsn: x, duration: 5}", `invalid "duration"`},
		{"unsupported type", "{dsn: x, uint: 1}", "unsupported type uint"},
		{"unsupported interface", "{dsn: x, stringer: a}", "unsupported type fmt.Stringer"},
		{"invalid list item", "{dsn: x, ints: [1, y]}", `invalid "ints": item 1`},
		{"secret is not shown", "{dsn: x, pin: 12ab}", `invalid "pin": secret value is not a valid int`},
		{"root validation", "dsn: bad", "validate config: bad dsn"},
		{"nested validation", "{dsn: x, pool: {max: -1}}", `validate "pool": negative max`},
		{"invalid file", "[", "load "},
		{"duplicate key", "{dsn: x, tiny: 1, tiny: 2}", "already defined"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := propgen.Load[strictConfig](propgen.WithFiles(writeFile(t, tc.yaml)))
			assert.ErrorContains(t, err, tc.want)
			assert.NotContains(t, err.Error(), "12ab")
		})
	}
}

func TestLoad_NonStruct(t *testing.T) {
	_, err := propgen.Load[int](propgen.WithFiles())
	assert.ErrorContains(t, err, "must be a struct")
}

func TestLoad_DefaultFile(t *testing.T) {
	type config struct {
		Port int `cfg:"port" default:"1"`
	}

	tests := []struct {
		name  string
		files map[string]string
		want  int
	}{
		{"no file", nil, 1},
		{"yml", map[string]string{"application.yml": "port: 2"}, 2},
		{"yaml wins over yml", map[string]string{"application.yml": "port: 2", "application.yaml": "port: 3"}, 3},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for name, content := range tc.files {
				require.NoError(t, os.WriteFile(name, []byte(content), 0o600))
			}
			cfg, err := propgen.Load[config]()
			require.NoError(t, err)
			assert.Equal(t, tc.want, cfg.Port)
		})
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := propgen.Load[strictConfig](propgen.WithFiles("missing.yaml"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}
