package propgen

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

type Validator interface {
	Validate() error
}

type Option func(*options)

type options struct {
	envPrefix string
	files     []string
}

func WithEnvPrefix(prefix string) Option {
	return func(o *options) { o.envPrefix = prefix }
}

func WithFiles(paths ...string) Option {
	return func(o *options) { o.files = paths }
}

type Loader struct {
	k         *koanf.Koanf
	envPrefix string
}

var durationType = reflect.TypeOf(time.Duration(0))

func NewLoader(envPrefix string, yamlPaths ...string) (*Loader, error) {
	k := koanf.New(".")
	for _, p := range yamlPaths {
		if err := k.Load(file.Provider(p), yaml.Parser()); err != nil {
			return nil, fmt.Errorf("load %s: %w", p, err)
		}
	}
	return &Loader{
		k:         k,
		envPrefix: strings.TrimSuffix(strings.ToUpper(envPrefix), "_"),
	}, nil
}

func Load[T any](opts ...Option) (*T, error) {
	cfg := options{envPrefix: "APP", files: []string{"application.yaml"}}
	for _, fn := range opts {
		fn(&cfg)
	}
	loader, err := NewLoader(cfg.envPrefix, cfg.files...)
	if err != nil {
		return nil, err
	}
	return Bind[T](loader, "")
}

func Bind[T any](l *Loader, prefix string) (*T, error) {
	var out T
	rv := reflect.ValueOf(&out).Elem()
	if err := l.bindStruct(rv, prefix); err != nil {
		return nil, err
	}
	if v, ok := any(&out).(Validator); ok {
		if err := v.Validate(); err != nil {
			return nil, fmt.Errorf("validate [%s]: %w", prefix, err)
		}
	}
	return &out, nil
}

func (l *Loader) toEnvKey(fullPath string) string {
	clean := strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(fullPath))
	if l.envPrefix != "" {
		return l.envPrefix + "_" + clean
	}
	return clean
}

func (l *Loader) formatKoanfVal(path string) string {
	val := l.k.Get(path)
	if slice, ok := val.([]any); ok {
		parts := make([]string, len(slice))
		for i, item := range slice {
			parts[i] = fmt.Sprint(item)
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(val)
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
		defVal, hasDef := ft.Tag.Lookup("default")
		required := ft.Tag.Get("required") == "true"

		var raw string
		var found bool
		if v, ok := os.LookupEnv(envKey); ok {
			raw, found = v, true
		} else if l.k.Exists(fullPath) {
			raw, found = l.formatKoanfVal(fullPath), true
		} else if hasDef {
			raw, found = defVal, true
		}

		if !found {
			if required {
				errs = append(errs, fmt.Errorf("missing required %q (or env %s)", fullPath, envKey))
			}
			continue
		}

		if err := setField(fv, raw); err != nil {
			errs = append(errs, fmt.Errorf("invalid %q: %w", fullPath, err))
		}
	}
	return errors.Join(errs...)
}

func setField(fv reflect.Value, raw string) error {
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
		n, err := strconv.ParseInt(raw, 10, 64)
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
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return err
		}
		fv.SetFloat(f)
	case reflect.Slice:
		if fv.Type().Elem().Kind() == reflect.String {
			if strings.TrimSpace(raw) == "" {
				fv.Set(reflect.MakeSlice(fv.Type(), 0, 0))
				return nil
			}
			parts := strings.Split(raw, ",")
			for i := range parts {
				parts[i] = strings.TrimSpace(parts[i])
			}
			fv.Set(reflect.ValueOf(parts))
			return nil
		}
		return fmt.Errorf("unsupported slice type %s", fv.Type())
	default:
		return fmt.Errorf("unsupported type %s", fv.Type())
	}
	return nil
}
