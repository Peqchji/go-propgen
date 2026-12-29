package propgen_test

import (
	"errors"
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

func load[T any](t *testing.T, content string) (*T, error) {
	t.Helper()

	return propgen.Load[T](propgen.WithFiles(writeFile(t, content)))
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(old) })
}

type serverConfig struct {
	Server struct {
		Port        int           `cfg:"port" default:"1"`
		ReadTimeout time.Duration `cfg:"read-timeout" default:"5s"`
	} `cfg:"server"`
}

func TestLoad_Precedence(t *testing.T) {
	const content = "server:\n  port: 2\n"

	cfg, err := load[serverConfig](t, "")
	require.NoError(t, err)
	assert.Equal(t, 1, cfg.Server.Port)
	assert.Equal(t, 5*time.Second, cfg.Server.ReadTimeout)

	cfg, err = load[serverConfig](t, content)
	require.NoError(t, err)
	assert.Equal(t, 2, cfg.Server.Port)

	cfg, err = propgen.Load[serverConfig](propgen.WithFiles(
		writeFile(t, content), writeFile(t, "server:\n  read-timeout: 7s\n")))
	require.NoError(t, err)
	assert.Equal(t, 2, cfg.Server.Port)
	assert.Equal(t, 7*time.Second, cfg.Server.ReadTimeout)

	t.Setenv("APP_SERVER_PORT", "3")
	t.Setenv("APP_SERVER_READ_TIMEOUT", "9s")
	cfg, err = load[serverConfig](t, content)
	require.NoError(t, err)
	assert.Equal(t, 3, cfg.Server.Port)
	assert.Equal(t, 9*time.Second, cfg.Server.ReadTimeout)
}

func TestLoad_NullIsNotSet(t *testing.T) {
	type config struct {
		Plain   string   `cfg:"plain"`
		Default string   `cfg:"default" default:"d"`
		List    []string `cfg:"list"`
	}

	cfg, err := load[config](t, "plain:\ndefault: null\nlist: ~\n")
	require.NoError(t, err)
	assert.Equal(t, config{Default: "d"}, *cfg)
}

func TestLoad_Required(t *testing.T) {
	type config struct {
		DSN string `cfg:"dsn" required:"true" default:"ignored"`
	}

	for name, content := range map[string]string{
		"missing": "", "null": "dsn:\n", "empty": "dsn: \"\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load[config](t, content)
			require.ErrorContains(t, err, `missing required "dsn"`)
			assert.ErrorContains(t, err, "APP_DSN")
		})
	}

	t.Setenv("APP_DSN", "x")
	cfg, err := load[config](t, "")
	require.NoError(t, err)
	assert.Equal(t, "x", cfg.DSN)
}

func TestLoad_Lists(t *testing.T) {
	type name string
	type config struct {
		Strings   []string        `cfg:"strings"`
		Named     []name          `cfg:"named"`
		Ints      []int           `cfg:"ints"`
		Durations []time.Duration `cfg:"durations"`
		Any       []any           `cfg:"any"`
		Matrix    [][]int         `cfg:"matrix"`
		Simple    []string        `cfg:"simple" default:"a, b"`
		JSON      []string        `cfg:"json" default:"[\"x,y\",\"z\"]"`
		Bracket   []string        `cfg:"bracket" default:"[::1],b"`
	}

	cfg, err := load[config](t, `
strings: ['x,y', z]
named: [n]
ints: [1, 2]
durations: [1s, 2m]
any: [1, a]
matrix: [[1, 2], [3]]
`)
	require.NoError(t, err)
	assert.Equal(t, config{
		Strings:   []string{"x,y", "z"},
		Named:     []name{"n"},
		Ints:      []int{1, 2},
		Durations: []time.Duration{time.Second, 2 * time.Minute},
		Any:       []any{1, "a"},
		Matrix:    [][]int{{1, 2}, {3}},
		Simple:    []string{"a", "b"},
		JSON:      []string{"x,y", "z"},
		Bracket:   []string{"[::1]", "b"},
	}, *cfg)

	t.Setenv("APP_INTS", "4, 5")
	cfg, err = load[config](t, "strings: []\nany: []\n")
	require.NoError(t, err)
	assert.Equal(t, []int{4, 5}, cfg.Ints)
	assert.Equal(t, []string{}, cfg.Strings)
	assert.Equal(t, []any{}, cfg.Any)

	t.Setenv("APP_INTS", "4,x")
	_, err = load[config](t, "")
	assert.ErrorContains(t, err, `invalid "ints": item 1`)
}

func TestLoad_KeepsDateText(t *testing.T) {
	type config struct {
		Date  string   `cfg:"date"`
		Dates []string `cfg:"dates"`
	}

	cfg, err := load[config](t, "date: 2024-01-02\ndates: [2024-01-02T03:04:05Z]\n")
	require.NoError(t, err)
	assert.Equal(t, "2024-01-02", cfg.Date)
	assert.Equal(t, []string{"2024-01-02T03:04:05Z"}, cfg.Dates)
}

func TestLoad_InvalidValues(t *testing.T) {
	type config struct {
		Small  int8 `cfg:"small"`
		Secret int  `cfg:"secret" secret:"true"`
	}

	_, err := load[config](t, "small: 300\nsecret: hunter2\n")
	require.ErrorContains(t, err, `invalid "small"`)
	assert.ErrorContains(t, err, "out of range")
	assert.ErrorContains(t, err, `invalid "secret"`)
	assert.NotContains(t, err.Error(), "hunter2")
}

func TestLoad_NonStruct(t *testing.T) {
	_, err := load[int](t, "")
	assert.ErrorContains(t, err, "must be a struct")
}

var errInvalid = errors.New("max must be set")

type validated struct {
	Max int `cfg:"max"`
}

func (v *validated) Validate() error {
	if v.Max == 0 {
		return errInvalid
	}

	return nil
}

func TestLoad_Validate(t *testing.T) {
	type config struct {
		Pool validated `cfg:"pool"`
	}

	_, err := load[validated](t, "")
	require.ErrorIs(t, err, errInvalid)

	_, err = load[config](t, "")
	require.ErrorIs(t, err, errInvalid)
	assert.ErrorContains(t, err, `validate "pool"`)

	_, err = load[config](t, "pool:\n  max: 1\n")
	assert.NoError(t, err)
}

func TestLoad_DefaultFile(t *testing.T) {
	chdir(t, t.TempDir())
	t.Setenv("APP_SERVER_READ_TIMEOUT", "9s")

	cfg, err := propgen.Load[serverConfig]()
	require.NoError(t, err, "no file is needed when none was asked for")
	assert.Equal(t, 9*time.Second, cfg.Server.ReadTimeout)

	require.NoError(t, os.WriteFile("application.yml", []byte("server:\n  port: 2\n"), 0o600))
	cfg, err = propgen.Load[serverConfig]()
	require.NoError(t, err)
	assert.Equal(t, 2, cfg.Server.Port)

	require.NoError(t, os.WriteFile("application.yaml", []byte("server:\n  port: 3\n"), 0o600))
	cfg, err = propgen.Load[serverConfig]()
	require.NoError(t, err)
	assert.Equal(t, 3, cfg.Server.Port)

	_, err = propgen.Load[serverConfig](propgen.WithFiles("missing.yaml"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}
