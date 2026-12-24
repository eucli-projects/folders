> 归属：[开发工具](../README.md)

# general-verification-tools：长期验证原子

本目录存放 `folders` 的长期验证工具，一个工具一个子目录。全部工具可独立直调，并由仓根 `eucli-run.json` 的薄封装按动作名自由叠层：底层原子只做一件事，上层封装只做串行编排，支持任意多层嵌套。

## 原子清单

| 原子 | 入口 | 职责 |
| --- | --- | --- |
| [`verify-static-lint`](verify-static-lint/README.md) | `node .dev-tools/general-verification-tools/verify-static-lint/run.mjs` | 三语言统一静态检查：`tsc --noEmit`、`eslint .`、Go `golangci-lint`、Rust `cargo clippy -- -D warnings`；`--rust-test` 复用同一零污染保护执行 Rust 单测 |
| [`verify-secret-scan`](verify-secret-scan/README.md) | `node .dev-tools/general-verification-tools/verify-secret-scan/run.mjs` | 静态密钥扫描：以仓根 `.gitleaks.toml`（继承上游默认规则集）扫描工作树、暂存区与全量历史，命中内容强制脱敏 |
| [`verify-doc-check`](verify-doc-check/README.md) | `node .dev-tools/general-verification-tools/verify-doc-check/run.mjs` | 静态文档体检：基于 `edm` 校验死链、野文档、根 `README.md` 一跳直达硬门禁（`depth-exceeded`）与全部 Git 依赖锚点 |
| [`verify-isolation`](verify-isolation/README.md) | `node .dev-tools/general-verification-tools/verify-isolation/run.mjs` | 完整自隔离自检：同机双侧车/双桌面并发隔离、数据目录锁冲突拒绝、端口冲突拒绝、`CLI > Env > launch.local.json` 优先级、哨兵主目录与工作区零污染 |
| [`verify-ui-light`](verify-ui-light/README.md) | `node .dev-tools/general-verification-tools/verify-ui-light/run.mjs` | 轻量快检档：仓内 `localinst` 自隔离会话托管真实 Go 后台与 Vite 开发服务器，无头原生 CDP 完成核心交互、外部控制与真实 CLI 联动、全部分组持久化和截图留证 |
| [`verify-ui-property`](verify-ui-property/README.md) | `node .dev-tools/general-verification-tools/verify-ui-property/run.mjs` | 界面级随机属性探索：确定性 Mulberry32 序列驱动无头原生 CDP 执行多步加权交互，逐步校验硬不变量，失败时留存种子、完整轨迹与故障截图 |
| [`verify-desktop-silent`](verify-desktop-silent/README.md) | `node .dev-tools/general-verification-tools/verify-desktop-silent/run.mjs` | 完整静默实机档：隔离目录内组装桌面副本并通过 CLI 参数静默启动真实 Tauri 客户端，原生 CDP 硬验收隐藏窗口、进程树清零、CDP 端口关闭与真机运行时 |
| [`verify-testdata`](verify-testdata/README.md) | `node .dev-tools/general-verification-tools/verify-testdata/run.mjs` | 测试数据端到端验收：仓内 `localinst` 自隔离会话内真实侧车 RPC 核验生成数据、冻结异常样本反证与 `clean` 安全回收 |

## `eucli-run` 封装入口

下列封装均通过 `node scripts/run-eucli-actions.mjs <动作名>` 直接驱动（与 GitHub Actions 云端 CI 共享同一入口），也可通过 `eucli-run` 调用：

| 封装 | 串行动作 | 用途 |
| --- | --- | --- |
| `verify-static` | `atom-static-lint` → `atom-secret-scan` → `atom-doc-check` → `atom-version-check` | 静态检查、密钥扫描、文档一跳门禁与版本一致性 |
| `verify-unit` | `atom-test-build` → `atom-test-unit` → `atom-test-layout` → `atom-test-go` → `atom-test-cli` → `atom-test-cli-integration` → `atom-test-rust` → `atom-test-property` → `atom-test-secret-scan` → `atom-test-doc-check` → `atom-test-testdata` → `atom-test-localinst` → `atom-test-ci-route` → `atom-test-dev-preview` | 构建脚本单测、Vitest 单测、布局分组单测、Go 与 CLI 单测、真实 CLI 进程联测、Rust 单测、域属性单测、密钥扫描单测、文档体检单测、测试数据生成器单测、自隔离公共层、云端路由与 `dev-preview` 离线单测 |
| `verify-ui-fast` | `atom-ui-light` → `atom-ui-property` | 轻量界面验收与界面级随机属性探索 |
| `verify-instances` | `ci-route`（默认路由至云端 CI） | 默认接管/触发云端 CI 实机全链路验收 |
| `verify-instances-local` | `atom-verify-isolation` → `atom-inst-testdata` → `verify-ui-fast` → `atom-desktop-silent` | 本机兜底与 Windows 云端 CI 实际执行的实机全链路验收：自隔离自检、测试数据真机验收、界面快检与属性探索、静默桌面验收 |
| `verify-all` | `ci-route`（默认路由至云端 CI） | 默认接管/触发云端 CI 全量闭环验收 |
| `verify-all-local` | `verify-static` → `verify-unit` → `verify-instances-local` | 本机兜底的全量闭环：静态、单测与实机全链路验收 |
| `verify-fast` | `verify-static` → `atom-test-property` → `atom-test-cli-integration` → `atom-ui-light` | 静态检查、域属性单测与CLI 联调和轻量界面验收的快速回归 |

密钥扫描与文档体检相关动作：

- `atom-secret-scan`：以仓根 `.gitleaks.toml` 依次执行 `dir`、`staged`、`git` 三种范围的静态密钥扫描（默认 `all`）；
- `atom-test-secret-scan`：密钥扫描原子的参数解析、三级定位与真实 `gitleaks` 负向反证单测；
- `atom-doc-check`：调用本机 `edm` 执行全仓严格文档体检与一跳直达硬门禁；
- `atom-test-doc-check`：文档体检原子的参数解析、三级定位与真实 `edm` 两跳/死链负向反证单测。

属性测试相关动作：

- `atom-test-property`：`pnpm run test:property`，以固定种子运行 `src/**/*.property.test.ts` 的 fast-check 域属性单测（`PROPERTY_SEED` 可覆盖复现）；
- `atom-ui-property`：`node .dev-tools/general-verification-tools/verify-ui-property/run.mjs`，以默认种子与步数执行界面级随机属性探索。

测试数据相关动作：

- `testdata-list`：`node .dev-tools/eucli-testdata/cli.mjs list`，列出生成器已挂载的预设与主题；
- `atom-test-testdata`：生成器与端到端验收原子的 `node:test` 单测；
- `atom-inst-testdata`：`node .dev-tools/general-verification-tools/verify-testdata/run.mjs`，真机验收生成数据与冻结异常样本。

在仓库根直接通过内置执行器或 `eucli-run` 运行封装：

```text
node scripts/run-eucli-actions.mjs --list
node scripts/run-eucli-actions.mjs verify-static
node scripts/run-eucli-actions.mjs verify-unit
eucli-run run folders verify-static
eucli-run run folders verify-unit
```

封装统一由仓库内置的零依赖动作执行器 `scripts/run-eucli-actions.mjs` 驱动：只按动作名从 `eucli-run.json` 取值并串行执行，支持封装嵌套调用、以调用栈阻止循环引用，任一动作失败立即透传退出码；与 GitHub Actions Windows 云端 CI 共享同一套执行语义。

<!-- edm-dep: eucli-run.json @ 4e9be060b5a7 -->
