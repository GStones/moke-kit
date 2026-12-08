# moke-kit

[![Go Report Card](https://goreportcard.com/badge/github.com/gstones/moke-kit)](https://goreportcard.com/report/github.com/gstones/moke-kit)
[![Go Reference](https://pkg.go.dev/badge/github.com/GStones/moke-kit.svg)](https://pkg.go.dev/github.com/GStones/moke-kit)
[![Release](https://img.shields.io/github/v/release/gstones/moke-kit.svg?style=flat-square)](https://github.com/GStones/moke-kit)

#### English | [中文](./README_CN.md)

Go toolkit for assembling game / microservice backends (gRPC, HTTP gateway, TCP, Mongo, Redis, NATS) with [uber/fx](https://github.com/uber-go/fx) — like LEGO.

## Quick start

Create a project directly with the shared CLI:

```bash
go run ./cmd/moke new --name arena --module github.com/example/arena --preset game --dir ../arena
```

Available presets:

| Preset | Includes |
| --- | --- |
| `game` (default) | Game service, database and messaging modules, generated API code |
| `core` | Minimal Fx application |
| `local-worker` | Worker using the in-process message queue |

Or ask an AI coding agent that supports [Agent Skills](https://agentskills.io) in plain language, for example: “Create a turn-based game service called arena with a local worker.” The [`create-game`](./.agents/skills/create-game/SKILL.md) skill gathers only project-level choices and invokes the same CLI. Generated projects use a local `replace` to this checkout; remove or update it when moving to a released moke-kit version.

Needs on the machine: Go (see [`go.mod`](./go.mod)); the `game` preset also needs [buf](https://buf.build/docs/installation). Docker is only needed when you choose to run the generated game's local infrastructure.

## What you get

| Piece | Role |
| --- | --- |
| [`fxmain`](./fxmain) | `fxmain.Main(...)` full stack; `fxmain.Core(...)` thin entry |
| [`server`](./server) | gRPC / grpc-gateway / zinx (TCP·WS·KCP) |
| [`orm`](./orm) | Mongo, Redis/Dragonfly, GORM |
| [`mq`](./mq) | NATS + local MQ |
| [`3rd`](./3rd) | Auth, IAP, Agones, … |

Skills live under [`.agents/skills/`](./.agents/skills) ([Agent Skills](https://agentskills.io) layout). Reference apps: [moke-game/game](https://github.com/moke-game/game), [moke-game/platform](https://github.com/moke-game/platform). Version matrix: [COMPATIBILITY.md](./COMPATIBILITY.md).

## Runnable examples

- [`examples/full-stack`](./examples/full-stack): the batteries-included app graph.
- [`examples/core`](./examples/core): a thin worker with lifecycle hooks and no server or database.
- [`examples/local-worker`](./examples/local-worker): compose `fxmain.Core`, the MQ router, and the in-process queue; no external broker is required.

Run an example with `go run ./examples/full-stack`, `go run ./examples/core`, or `go run ./examples/local-worker`. Stop with Ctrl+C to exercise Fx shutdown hooks. CI compiles these examples as part of `go test ./...`.

## Next steps

- Add RPCs — ask your AI / [`add-game-rpc`](./.agents/skills/add-game-rpc/SKILL.md)
- Wire more modules — ask your AI / [`compose-moke-modules`](./.agents/skills/compose-moke-modules/SKILL.md)
- Kit self-test: `go test -race ./...`

## License

[LICENSE](./LICENSE)
