---
name: create-game
description: Create and validate a game server project from moke-kit presets. Use when the user asks to create a game, new game project, bootstrap from moke-kit, /create-game, or generate a game server scaffold.
---

# Create a game based on moke-kit

Give the user a working project without exposing moke-kit module wiring. Use the `moke new` command as the single source of truth for generation and validation. Do **not** use `gonew`, `moke-layout`, or a `demo` rename flow.

## Gather requirements

Ask only if missing:

1. **Project name** — lowercase (`arena`)
2. **Output directory** — default `../{name}` beside the moke-kit checkout (or `./{name}` if the user prefers)
3. **Project type** — default `game`; use `core` for a minimal app or `local-worker` for a worker with an in-process queue
4. **Module path** — ask only when the user has a preferred Go import path; otherwise use `example.com/{name}`
5. **Platform stubs?** — default no, and only relevant to the `game` preset

Do not ask the user to choose Fx, server, ORM, or message-queue modules. Choose the preset from their product-level request.

## 1) Scaffold

From the **moke-kit repository root**, use the shared CLI:

```bash
go run ./cmd/moke new \
  --name <name> \
  --module <module> \
  --dir <out> \
  --preset <game|core|local-worker>
```

`--module` may be omitted to use `example.com/<name>`. For the `game` preset, add `--with-platform` only when requested. The CLI uses this checkout of moke-kit, resolves dependencies, and runs `go test ./...`; only the `game` preset also generates API code with Buf. If a required tool or validation fails, report the error rather than claiming success.

## 2) Run (only when requested)

For the `game` preset, local infrastructure and the service can be started with:
```bash
cd <out>
docker compose -f ./deployment/docker-compose/infrastructure.yaml up -d
go run ./cmd/<name>/service/main.go
```

Do not start Docker containers or leave a service running unless the user asked to run it. If started, use a dedicated terminal, smoke the HTTP endpoint, and report the output path and run command. `core` and `local-worker` run with `go run .`.

## Hard rules

- Treat `cmd/moke` as the generation interface; do not copy template files by hand.
- Never call `gonew` or depend on `github.com/gstones/moke-layout`
- Never leave `demo` / `game0` names unless chosen as `--name`
- Do not hand-edit `api/gen/**`
- Register via `sfx.GrpcServiceResult` / `GatewayServiceResult` / `ZinxServiceResult`
- Do not add platform module deps unless asked

## Done checklist

- [ ] `moke new` succeeded
- [ ] Generated project validation passed
- [ ] User knows where the project is and how to run it

Later: `add-game-rpc`, `compose-moke-modules`.
