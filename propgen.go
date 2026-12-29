// Package propgen binds layered configuration to typed structs. Values come
// from environment variables, then config files, then default struct tags.
package propgen

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Validator runs on the config and its nested structs, innermost first.
type Validator interface {
	Validate() error
}

// Option configures Load.
type Option func(*options)

type options struct {
	envPrefix string
	files     []string
	filesSet  bool
}

var defaultFiles = []string{"application.yaml", "application.yml"}

// WithEnvPrefix sets the prefix of environment variable names. The default is APP.
func WithEnvPrefix(prefix string) Option {
	return func(o *options) { o.envPrefix = prefix }
}

// WithFiles sets the config files, which must exist; later files override earlier ones.
func WithFiles(paths ...string) Option {
	return func(o *options) { o.files, o.filesSet = paths, true }
}

// Loader holds parsed config files and binds them, with environment overrides, to structs.
type Loader struct {
	k         *koanf.Koanf
	envPrefix string
}

var durationType = reflect.TypeOf(time.Duration(0))

// NewLoader reads the given YAML files; later files override earlier ones.
func NewLoader(envPrefix string, yamlPaths ...string) (*Loader, error) {
	k := koanf.New(".")
	for _, p := range yamlPaths {
		if err := k.Load(file.Provider(p), yamlParser{}); err != nil {
			return nil, fmt.Errorf("load %s: %w", p, err)
		}
	}
	return &Loader{
		k:         k,
		envPrefix: strings.TrimSuffix(strings.ToUpper(envPrefix), "_"),
	}, nil
}

// Load reads the configuration into a new T, which must be a struct. Without
// WithFiles it uses application.yaml or application.yml if one is present.
func Load[T any](opts ...Option) (*T, error) {
	cfg := options{envPrefix: "APP"}
	for _, fn := range opts {
		fn(&cfg)
	}
	if !cfg.filesSet {
		cfg.files = findDefaultFile()
	}
	loader, err := NewLoader(cfg.envPrefix, cfg.files...)
	if err != nil {
		return nil, err
	}
	return Bind[T](loader, "")
}

func findDefaultFile() []string {
	for _, p := range defaultFiles {
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			return []string{p}
		}
	}
	return nil
}

// Bind fills a new T, which must be a struct, from the values under prefix. An
// empty prefix binds the whole configuration.
func Bind[T any](l *Loader, prefix string) (*T, error) {
	var out T
	rv := reflect.ValueOf(&out).Elem()
	if rv.Kind() != reflect.Struct {
		return nil, fmt.Errorf("config type must be a struct, got %s", rv.Type())
	}
	if err := l.bindStruct(rv, prefix); err != nil {
		return nil, err
	}
	return &out, nil
}

func validate(sv reflect.Value, path string) error {
	v, ok := sv.Addr().Interface().(Validator)
	if !ok {
		return nil
	}
	if err := v.Validate(); err != nil {
		if path == "" {
			return fmt.Errorf("validate config: %w", err)
		}
		return fmt.Errorf("validate %q: %w", path, err)
	}
	return nil
}

func (l *Loader) toEnvKey(fullPath string) string {
	clean := strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(fullPath))
	if l.envPrefix != "" {
		return l.envPrefix + "_" + clean
	}
	return clean
}

func (l *Loader) bindStruct(sv reflect.Value, prefix string) error {
	st := sv.Type()
	var errs []error

	for i := 0; i < sv.NumField(); i++ {
		fv := sv.Field(i)
		ft := st.Field(i)
		if !fv.CanSet() {
			continue
		}

		keyName := ft.Tag.Get("cfg")
		if keyName == "-" {
			continue
		}
		if keyName == "" {
			keyName = strings.ToLower(ft.Name)
		}

		fullPath := keyName
		if prefix != "" {
			fullPath = prefix + "." + keyName
		}

		if fv.Kind() == reflect.Struct && fv.Type() != durationType {
			if err := l.bindStruct(fv, fullPath); err != nil {
				errs = append(errs, err)
			}
			continue
		}

		envKey := l.toEnvKey(fullPath)
		required := ft.Tag.Get("required") == "true"

		val := l.lookup(ft, fullPath, envKey, required)
		if val == nil || (required && val == "") {
			if required {
				errs = append(errs, fmt.Errorf("missing required %q (or env %s)", fullPath, envKey))
			}
			continue
		}

		if err := setValue(fv, val); err != nil {
			if ft.Tag.Get("secret") == "true" {
				// The underlying error quotes the value.
				err = fmt.Errorf("secret value is not a valid %s", fv.Type())
			}
			errs = append(errs, fmt.Errorf("invalid %q: %w", fullPath, err))
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return validate(sv, prefix)
}

func (l *Loader) lookup(ft reflect.StructField, fullPath, envKey string, required bool) any {
	if v, ok := os.LookupEnv(envKey); ok {
		return v
	}
	if v := l.k.Get(fullPath); v != nil {
		return v
	}
	if def, ok := ft.Tag.Lookup("default"); ok && !required {
		return parseDefault(ft.Type, def)
	}
	return nil
}

func parseDefault(t reflect.Type, def string) any {
	if t.Kind() != reflect.Slice {
		return def
	}
	var items []string
	if err := json.Unmarshal([]byte(def), &items); err != nil {
		return def
	}
	return toAnySlice(items)
}

func toAnySlice(items []string) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}

func splitList(raw string) []any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return toAnySlice(parts)
}

func formatScalar(val any) string {
	if items, ok := val.([]any); ok {
		parts := make([]string, len(items))
		for i, item := range items {
			parts[i] = fmt.Sprint(item)
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(val)
}

func setValue(fv reflect.Value, val any) error {
	if val == nil {
		return nil
	}

	switch {
	case fv.Kind() == reflect.Interface && fv.NumMethod() == 0:
		fv.Set(reflect.ValueOf(val))
		return nil
	case fv.Kind() == reflect.Slice:
		items, ok := val.([]any)
		if !ok {
			items = splitList(formatScalar(val))
		}
		out := reflect.MakeSlice(fv.Type(), len(items), len(items))
		for i, item := range items {
			if err := setValue(out.Index(i), item); err != nil {
				return fmt.Errorf("item %d: %w", i, err)
			}
		}
		fv.Set(out)
		return nil
	default:
		return setScalar(fv, formatScalar(val))
	}
}

func setScalar(fv reflect.Value, raw string) error {
	if fv.Type() == durationType {
		d, err := time.ParseDuration(raw)
		if err != nil {
			return err
		}
		fv.SetInt(int64(d))
		return nil
	}
	switch fv.Kind() {
	case reflect.String:
		fv.SetString(raw)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(raw, 10, fv.Type().Bits())
		if err != nil {
			return err
		}
		fv.SetInt(n)
	case reflect.Bool:
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return err
		}
		fv.SetBool(b)
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(raw, fv.Type().Bits())
		if err != nil {
			return err
		}
		fv.SetFloat(f)
	default:
		return fmt.Errorf("unsupported type %s", fv.Type())
	}
	return nil
}
