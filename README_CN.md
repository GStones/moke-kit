# moke-kit

[![Go Report Card](https://goreportcard.com/badge/github.com/gstones/moke-kit)](https://goreportcard.com/report/github.com/gstones/moke-kit)
[![Go Reference](https://pkg.go.dev/badge/github.com/GStones/moke-kit.svg)](https://pkg.go.dev/github.com/GStones/moke-kit)
[![Release](https://img.shields.io/github/v/release/gstones/moke-kit.svg?style=flat-square)](https://github.com/GStones/moke-kit)

#### [English](./README.md) | 中文

用 [uber/fx](https://github.com/uber-go/fx) 组装游戏 / 微服务后端的 Go 工具包（gRPC、HTTP gateway、TCP、Mongo、Redis、NATS）——像搭 LEGO。

## 快速开始

直接用统一 CLI 创建项目：

```bash
go run ./cmd/moke new --name arena --module github.com/example/arena --preset game --dir ../arena
```

可选预设：

| 预设 | 内容 |
| --- | --- |
| `game`（默认） | 游戏服务、数据库与消息队列模块、生成 API 代码 |
| `core` | 精简 Fx 应用 |
| `local-worker` | 使用进程内消息队列的 worker |

也可以用自然语言让支持 [Agent Skills](https://agentskills.io) 的 AI 编程助手创建项目，例如：“用 moke-kit 创建一个名为 arena 的回合制游戏服务，并使用本地 worker。”仓库中的 [`create-game`](./.agents/skills/create-game/SKILL.md) Skill 只收集项目层面的选择，并调用同一个 CLI。生成项目会通过本地 `replace` 使用当前 moke-kit checkout；迁移到已发布版本或其他机器时，请移除或更新该配置。

本机需具备 Go（见 [`go.mod`](./go.mod)）；`game` 预设还需要 [buf](https://buf.build/docs/installation)。只有选择运行游戏的本地基础设施时才需要 Docker。

## 模块一览

| 目录 | 作用 |
| --- | --- |
| [`fxmain`](./fxmain) | `fxmain.Main(...)` 全量栈；`fxmain.Core(...)` 精简入口 |
| [`server`](./server) | gRPC / grpc-gateway / zinx（TCP·WS·KCP） |
| [`orm`](./orm) | Mongo、Redis/Dragonfly、GORM |
| [`mq`](./mq) | NATS + 本地 MQ |
| [`3rd`](./3rd) | Auth、IAP、Agones 等 |

Skill 位于 [`.agents/skills/`](./.agents/skills)（[Agent Skills](https://agentskills.io) 标准布局）。参考项目：[moke-game/game](https://github.com/moke-game/game)、[moke-game/platform](https://github.com/moke-game/platform)。版本矩阵：[COMPATIBILITY.md](./COMPATIBILITY.md)。

## 可运行示例

- [`examples/full-stack`](./examples/full-stack)：默认的全量应用模块图。
- [`examples/core`](./examples/core)：不启用服务器或数据库的精简 worker，展示 Fx 生命周期钩子。
- [`examples/local-worker`](./examples/local-worker)：组合 `fxmain.Core`、MQ 路由和进程内队列，无需外部 broker。

可运行 `go run ./examples/full-stack`、`go run ./examples/core` 或 `go run ./examples/local-worker`。按 Ctrl+C 退出可观察 Fx 关闭钩子。CI 会通过 `go test ./...` 编译这些示例。

## 接下来

- 加 RPC — 让 AI 执行 / [`add-game-rpc`](./.agents/skills/add-game-rpc/SKILL.md)
- 组装更多模块 — 让 AI 执行 / [`compose-moke-modules`](./.agents/skills/compose-moke-modules/SKILL.md)
- 开发本仓库：`go test -race ./...`

## 许可证

[LICENSE](./LICENSE)
