# folders

收藏集 Fast Window v5 桌面应用（Tauri v2 壳 + Go sidecar 架构）。

**职责边界**
- 负责：以分组与桌面视图管理本地文件夹、网址与文件收藏；桌面壳仅维护数据目录指针，业务数据与版本迁移由 Go sidecar 自治管理（迁移失败保留 `_migration-recovery` 恢复包，绝不覆盖重置用户数据）。
- 不负责：维护独立外部私有发布 CLI；桌面应用与独立 CLI 的打包封装、校验与发布统一由本仓 GitHub Actions 云端发布流程（基于 `eucli-projects/fast-window-release-workflows` 与 `eucli-projects/eucli-cli-release-workflows`）完成，无外部私有 CLI 依赖。

## 场景速查（先用现成工具，不另起炉灶）

- **本地看桌面效果 / 调试**：用 [dev-preview](.dev-tools/dev-preview/README.md) 一键拉起隔离桌面实例（支持自动灌数、分配 CDP 端口与静默模式），不散装起进程。
- **造测试数据**：优先用 [eucli-testdata](.dev-tools/eucli-testdata/README.md) 生成空桌面、演示态、压力态或损坏样本，缺场景往生成器里补，不手拼假数据。
- **命令行操作收藏集**：用独立 CLI [folders-cli](cli/README.md)（底层走 [本机控制接口](control/README.md)），不直接手改落盘数据文件。
- **改动验收**：统一走 `eucli-run.json` 动作（轻检跑本机 `verify-static` / `verify-unit` / `verify-fast`，重型真机 `verify-instances` / `verify-all` 默认经 [ci-route](.dev-tools/ci-route/README.md) 走云端 CI）。

## 完整总目录

### 一、开发、配置、接口与专题（[文档总索引](docs/README.md)）

| 章节 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [开发、构建与测试](docs/development.md) | 本地启动、Go sidecar / Tauri 构建、全量原子与封装验收清单、云端 CI 协作流 | 初次接手、本地开发、跑验证或提 PR 时 |
| [划词动作服务提供说明](docs/text-selection-service.md) | `text-selection.actions@1.0.0` 静态声明、通道隔离与 `add-collection` 动作契约 | 接入或核对收藏集划词直连服务时 |
| [命令行工具 (`folders-cli`)](cli/README.md) | 独立本机 CLI 连接方式、收藏集管理命令、构建与测试说明 | 使用命令行或自动化脚本管理收藏集时 |
| [本机控制接口 (`control/`)](control/README.md) | 外部 HTTP 控制协议、鉴权、接口路径与并发写入约定 | 对接外部工具或扩展 CLI 控制能力时 |
| [开发配置 (`dev/`)](dev/README.md) | 本机编译产物与发版包输出目录覆盖规则 | 需要把构建/打包输出改到自定义目录时 |
| [启动配置 (`launch/`)](launch/README.md) | 同机多实例隔离标识、数据目录与开发服务器端口配置 | 本机多分支或同时运行多份实例时 |
| [桌面网格模块 (`desktop-grid`)](src/shared/desktop-grid/README.md) | 业务无关的桌面图标网格组件边界、拖拽排斥布局与容器覆盖层 | 修改桌面网格布局、拖拽或复用该模块时 |

### 二、本地预览、造数与共享底座（[开发工具区](.dev-tools/README.md)）

| 工具 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [dev-preview](.dev-tools/dev-preview/README.md) | 本地隔离桌面预览启动器：自动灌数、分配 CDP 端口、支持静默启动与退出回收 | 一键拉起本地隔离桌面预览或联调时 |
| [eucli-testdata](.dev-tools/eucli-testdata/README.md) | 测试数据生成器：空桌面、展示集、压力桌面、定向注入与损坏/旧版样本 | 需要铺设可复现收藏集测试数据时 |
| [common (`localinst`)](.dev-tools/common/README.md) | 零依赖仓内自隔离与原生 CDP 共享底座（端口、哨兵主目录、工作区守卫与进程回收） | 维护或新增隔离验证与界面自动化原子时 |
| [ci-route](.dev-tools/ci-route/README.md) | 重型验证默认云端 CI 路由器（自动接管/触发云端，保留 `*-local` 本机兜底） | 理解或排查 `verify-all` / `verify-instances` 路由行为时 |

### 三、自动化验证工具（[长期验证原子](.dev-tools/general-verification-tools/README.md)）

| 验证原子 | 干嘛的 | 覆盖边界 |
| --- | --- | --- |
| [verify-static-lint](.dev-tools/general-verification-tools/verify-static-lint/README.md) | 三语言统一静态检查 | `tsc` / ESLint、Go `golangci-lint`、Rust `clippy` 与 `--rust-test` |
| [verify-secret-scan](.dev-tools/general-verification-tools/verify-secret-scan/README.md) | 静态密钥扫描 | 工作区、暂存区与全量历史 `gitleaks` 扫描 |
| [verify-doc-check](.dev-tools/general-verification-tools/verify-doc-check/README.md) | 静态文档体检 | 死链、野文档、根目录一跳直达硬门禁与锚点 `edm` 体检 |
| [verify-isolation](.dev-tools/general-verification-tools/verify-isolation/README.md) | 完整自隔离自检器（真机） | 同机双侧车与双桌面并发隔离、目录锁、端口冲突与参数优先级 |
| [verify-testdata](.dev-tools/general-verification-tools/verify-testdata/README.md) | 造数器真机端到端验收（真机） | 真实 Go 侧车 WebSocket RPC 核验、异常样本反证与安全回收 |
| [verify-ui-light](.dev-tools/general-verification-tools/verify-ui-light/README.md) | 轻量快检档界面自动化验收（真机） | 隔离 Vite + 真实侧车 + 无头浏览器原生 CDP 交互、CLI 联调与持久化 |
| [verify-ui-property](.dev-tools/general-verification-tools/verify-ui-property/README.md) | 界面级随机属性探索（真机） | 确定性 Mulberry32 序列驱动无头浏览器多步交互与硬不变量校验 |
| [verify-desktop-silent](.dev-tools/general-verification-tools/verify-desktop-silent/README.md) | 完整静默实机档桌面验收（真机） | 真实 Tauri 桌面程序 + WebView2 CDP + 静默窗口与进程树清零 |

## 发布（Release）

- **桌面应用（默认云端发布）**：
  - 预演：`gh workflow run release-app.yml -f dry_run=true`
  - 正式：`gh workflow run release-app.yml`（如需覆盖同版本产物可追加 `-f force=true`）
  - 产物发布至本仓 GitHub Releases，并自动更新 `eucli-projects/fast-window-plugins-download` 的 `catalog.json`。
- **独立 CLI（默认云端发布）**：
  - 预演：`gh workflow run release-cli.yml -f dry_run=true`
  - 正式：`gh workflow run release-cli.yml`（如需覆盖同版本产物可追加 `-f force=true`）
  - 产物发布至本仓 GitHub Releases，并自动更新 `eucli-projects/eucli-cli-release` 的 `catalog.json`。
- **凭据说明**：本仓为组织公开仓，云端发布工作流自动继承组织级 `INDEX_REPO_TOKEN`。
- **可选本地发布**：仅在明确要求本地执行时，使用同一套零依赖领域发布引擎（桌面应用：`node <fast-window-release-workflows>/bin/fw-release.mjs app ...`；独立 CLI：`node <eucli-cli-release-workflows>/bin/cli-release.mjs ...`），不使用已退役的旧版外部发布 CLI。

<!-- edm-dep: eucli-run.json @ 4e9be060b5a7 -->
