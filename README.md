# go-propgen

Config-centric Go struct generator and Spring Boot `@ConfigurationProperties`-style runtime binder. Write your config once (`.yaml`, `.json`, or `.env`), generate type-safe Go structs, and load layered values with safe environment overrides.

## Features
- **Multi-Format Codegen:** Generates idiomatic Go structs (`DSN`, `TLS`, `URL`, `time.Duration`, nested objects, and slices) from `.yaml`, `.json`, or `.env`.
- **Comment Directives:** Annotate keys with `# @required` and `# @secret` directly in your config file.
- **K8s-Safe Env Overrides:** Enforces an environment prefix (e.g., `APP_SERVER_PORT`) to prevent collisions with Kubernetes service variables.
- **Fail-Fast Validation:** Checks required fields on startup and automatically runs `Validate() error` on the config and any nested struct that implements it.

## Installation

```bash
go get github.com/Peqchji/go-propgen
```

## Quick Start

### 1. Define `application.yaml`

```yaml
server:
  # HTTP listen port
  port: 8080
  read-timeout: 5s

database:
  # Primary DB connection @required @secret
  dsn: ""
  max-conns: 25
```

### 2. Generate Go Structs

Add a `//go:generate` directive (e.g., in `internal/appconfig/gen.go`) and run `go generate ./...`:

```go
package appconfig

//go:generate go run github.com/Peqchji/go-propgen/cmd/propgen -in=../../application.yaml -out=config_gen.go -pkg=appconfig
```

### 3. Load in `main.go`

```go
package main

import (
	"fmt"
	"log"

	"github.com/Peqchji/go-propgen"
	"your-app/internal/appconfig"
)

func main() {
	cfg, err := appconfig.Load(
		propgen.WithEnvPrefix("APP"),
		propgen.WithFiles("application.yaml"),
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Listening on :%d (timeout %v)\n", cfg.Server.Port, cfg.Server.ReadTimeout)
}
```

Override any field at runtime via environment variables:

```bash
APP_DATABASE_DSN="postgres://localhost:5432/app" APP_SERVER_PORT=9090 go run .
```

## Value Precedence & CLI Flags

Values resolve in strict 3-layer order: **1. OS Environment (`<PREFIX>_*`)** -> **2. Config File(s)** -> **3. Generated Struct Default**.

- A key that is `null` or has no value counts as not set.
- `@required` fields must be given a non-empty value by the environment or a config file; they get no generated default.
- `@secret` values are never written into the generated code or into load errors. On an object or list, `@secret` covers everything inside it.
- Without `WithFiles`, `Load` uses `application.yaml` or `application.yml` if present, and otherwise only the environment and defaults. Files passed to `WithFiles` must exist.
- Lists in environment variables are comma-separated, so their items can't contain commas.

| Flag | Default | Description |
|---|---|---|
| `-in` | `application.yaml` | Input config file (`.yaml`, `.yml`, `.json`, `.env`) |
| `-out` | `config_gen.go` | Output generated Go file path |
| `-pkg` | `appconfig` | Target Go package name |
| `-runtime` | `github.com/Peqchji/go-propgen` | Runtime module import path |
