> 归属：[开发工具](../README.md)

# general-verification-tools：应用级验证插件

本目录存放 `folders` 面向前端、Rust 桌面壳与原生 CDP 桌面实机的应用级验证插件（通用 Go 静态检查、密钥扫描、文档体检、体系元自检、基线检查、底座隔离与可复现构建均已收口在 `.dev-tools/cmd/*`）。

## 插件清单

| 插件 | 入口 | 职责 |
| --- | --- | --- |
| [`verify-app-lint`](verify-app-lint/README.md) | `node .dev-tools/general-verification-tools/verify-app-lint/run.mjs` | 前端与 Rust 静态检查插槽：`tsc --noEmit`、类型感知 `eslint .`、Rust `cargo clippy --all-targets -- -D warnings`；`--rust-test` 复用同一零污染保护执行 Rust 单测 |
| [`verify-app-isolation`](verify-app-isolation/README.md) | `node .dev-tools/general-verification-tools/verify-app-isolation/run.mjs` | 真实侧车与桌面双开自隔离自检：同机双侧车/双桌面并发隔离、目录锁冲突（`FOLDERS_DATA_DIR_IN_USE`）、端口冲突与 `CLI > Env > launch.local.json` 优先级 |
| [`verify-app-testdata`](verify-app-testdata/README.md) | `node .dev-tools/general-verification-tools/verify-app-testdata/run.mjs` | 业务造数真机端到端验收：真实 Go 侧车 WebSocket RPC 核验、冻结异常样本反证与 `clean` 安全回收 |
| [`verify-ui-light`](verify-ui-light/README.md) | `node .dev-tools/general-verification-tools/verify-ui-light/run.mjs` | 轻量快检档：原生 CDP 驱动无头浏览器完成核心交互、外部控制与真实 CLI 联动、网页元数据、键盘导航与图标预加载验收 |
| [`verify-ui-property`](verify-ui-property/README.md) | `node .dev-tools/general-verification-tools/verify-ui-property/run.mjs` | 界面级随机属性探索：确定性 Mulberry32 序列驱动无头原生 CDP 执行多步加权交互并逐步校验硬不变量 |
| [`verify-desktop-silent`](verify-desktop-silent/README.md) | `node .dev-tools/general-verification-tools/verify-desktop-silent/run.mjs` | 完整静默实机档：隔离目录内静默启动真实 Tauri 桌面程序，原生 CDP 硬验收隐藏窗口、进程树清零与 CDP 端口关闭 |

## 通过 `run-actions` 编排执行

所有底层原子与上层封装统一通过 `.dev-tools/cmd/run-actions`（或 `eucli-run`）驱动仓根 `eucli-run.json`：

```powershell
go -C .dev-tools run ./cmd/run-actions --root .. --list
go -C .dev-tools run ./cmd/run-actions --root .. verify-static
go -C .dev-tools run ./cmd/run-actions --root .. verify-unit
go -C .dev-tools run ./cmd/run-actions --root .. verify-fast
go -C .dev-tools run ./cmd/run-actions --root .. verify-instances
```

<!-- edm-dep: eucli-run.json @ 95951e034270 -->
