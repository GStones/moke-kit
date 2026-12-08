# create-game template map

Templates live in `assets/template/`. Placeholders:

| Placeholder | Example |
| --- | --- |
| `__MODULE__` | `github.com/acme/arena` |
| `__NAME__` | `arena` |
| `__NAME_TITLE__` | `Arena` (first letter uppercased) |
| `__BUF_MODULE__` | `buf.build/acme/arena` |

**Replace `__NAME_TITLE__` and `__BUF_MODULE__` before `__NAME__` / `__MODULE__`.**

## Output tree

```text
<out>/
  go.mod
  buf.yaml
  buf.lock                  # pinned googleapis source dependency
  buf.gen.yaml
  README.md
  .env.example                # AUTH/TLS/CORS/NATS/Mongo/Redis
  api/<name>/<name>.proto
  api/gen/...                 # from buf generate
  cmd/<name>/service/main.go       # AllModule + dfx.AuthModule stub (TCP opt-in)
  cmd/<name>/service-thin/main.go  # fxmain.Core + explicit server/orm/mq
  cmd/<name>/client/main.go
  internal/services/<name>/...  # no WithoutAuth; UID from auth context only
  internal/clients/<name>/...
  pkg/dfx/...                 # AuthModule stub (swap for platform in main; not both)
  pkg/modules/<name>_module.go  # Grpc/Http/All modules have no auth provider
  deployment/docker-compose/...
  build/package/docker/Dockerfile
  .github/workflows/go.yml      # lint/vet/govulncheck/buf breaking
  .golangci.yml
  tests/common/common.js
  tests/<name>/<name>.js        # stub bearer or USE_PLATFORM_AUTH=1 Authenticate
  tests/<name>/*-k6.proto
  internal/services/<name>/domain/watch_test.go
```

## Preferred creation command

```bash
go run ./cmd/moke new \
  --name arena \
  --module github.com/acme/arena \
  --dir ./arena \
  --preset game
```

Presets: `game` (default, full game service with database and messaging), `core` (minimal Fx application), and `local-worker` (in-process queue worker). Go module requirements, the Buf source dependency, and code-generation plugin versions are pinned in the templates. The CLI owns validation and output generation; do not copy template files by hand. Do not use `gonew` / `moke-layout`.
