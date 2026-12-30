# folders

收藏集 Fast Window v5 桌面应用（Tauri v2 壳 + React/Vite 前端 + Go sidecar + 独立 `folders-cli` 架构），对齐 `eucli-repo-base@0.1.0` 与 `eucli-test-base@0.8.0` 开发治理底座。

**职责边界**
- 负责：以分组与桌面视图管理本地文件夹、网址与文件收藏；桌面壳仅维护数据目录指针，业务数据与版本迁移由 Go sidecar 自治管理（迁移失败保留 `_migration-recovery` 恢复包，绝不覆盖重置用户数据）。
- 不负责：维护独立外部私有发布 CLI；桌面应用与独立 CLI 的打包封装、校验与发布统一由本仓 GitHub Actions 云端发布流程（基于 `eucli-projects/fast-window-release-workflows` 与 `eucli-projects/eucli-cli-release-workflows`）完成，无外部私有 CLI 依赖。

## 场景速查（先用现成工具，不另起炉灶）

- **本地看桌面效果 / 调试**：用 [dev-preview](.dev-tools/dev-preview/README.md) 一键拉起隔离桌面实例（支持自动灌数、分配 CDP 端口与静默模式），不散装起进程。
- **造业务测试数据**：优先用 [folders 业务测试数据生成器](.dev-tools/eucli-testdata/README.md) 生成空桌面、演示态、压力态或损坏样本，缺场景往生成器里补，不手拼假数据。
- **命令行操作收藏集**：用独立 CLI [folders-cli](cli/README.md)（底层走 [本机控制接口](control/README.md)），不直接手改落盘数据文件。
- **改动验收**：统一经 [run-actions](.dev-tools/cmd/run-actions/README.md) 驱动 `eucli-run.json` 动作（轻检跑本机 `verify-static` / `verify-unit` / `verify-fast`，重型真机 `verify-instances` / `verify-all` 默认经 [ci-route](.dev-tools/cmd/ci-route/README.md) 走云端 CI）。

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

### 二、纯 Go 治理底座、造数与本地预览工具（[开发工具总索引](.dev-tools/README.md)）

| 工具 / 模块 | 干嘛的 | 什么时候翻阅 |
| --- | --- | --- |
| [共享支撑底座 (`common/`)](.dev-tools/common/README.md) | 纯标准库 Go 公共底座（`toolutil`/`localinst`/`testdatagen`/`ciroute`/`actionrunner`/`preview`）与原生 CDP 支撑（`node-cdp/`） | 维护或新增验证原子、造数引擎与原生 CDP 自动化脚本时 |
| [跨平台动作执行器 (`run-actions`)](.dev-tools/cmd/run-actions/README.md) | 读取 `eucli-run.json` 顺序编排薄封装动作，防循环调用并透传退出码 | 本地或云端 CI 触发组合验证动作时 |
| [云端 CI 路由器 (`ci-route`)](.dev-tools/cmd/ci-route/README.md) | 重型验证默认云端 CI 路由器（自动接管/触发云端，保留 `*-local` 本机兜底） | 理解或排查 `verify-all` / `verify-instances` 路由行为时 |
| [底座测试数据 CLI (`cmd/eucli-testdata`)](.dev-tools/cmd/eucli-testdata/README.md) | `eucli-test-base` 纯标准库 Go 造数底座命令行（供 `verify-testdata` 契约验收驱动） | 核对 Go 造数底座生命周期契约时 |
| [业务测试数据生成器 (`eucli-testdata`)](.dev-tools/eucli-testdata/README.md) | `folders` 业务测试数据生成器：空桌面、展示集、压力桌面、定向注入与损坏/旧版样本 | 需要铺设可复现收藏集测试数据时 |
| [本地隔离预览启动器 (`dev-preview`)](.dev-tools/dev-preview/README.md) | 本地隔离桌面预览启动器：自动灌数、分配 CDP 端口、支持静默启动与退出回收 | 一键拉起本地隔离桌面预览或联调时 |

### 三、基础底座验证原子（`eucli-test-base@0.8.0` 纯标准库 Go）

| 验证原子 | 干嘛的 | 覆盖边界 |
| --- | --- | --- |
| [verify-static-lint](.dev-tools/cmd/verify-static-lint/README.md) | Go 静态门禁原子 | `.dev-tools`、`backend-go`、`cli`、`control` 四模块的 `gofmt`、`go build`、`go vet`、`golangci-lint`（14 项 v2 基线 + `depguard` + `forbidigo`） |
| [verify-secret-scan](.dev-tools/cmd/verify-secret-scan/README.md) | 静态密钥扫描原子 | 工作区、暂存区与全量历史 `gitleaks` 脱敏扫描及运行时陷阱负向反证 |
| [verify-doc-check](.dev-tools/cmd/verify-doc-check/README.md) | 静态文档体检原子 | `edm` 严格模式死链、野文档、根 `README.md` 一跳硬门禁与双项负向反证 |
| [verify-ssot](.dev-tools/cmd/verify-ssot/README.md) | 单一事实源通用基线与定制引导原子 | 自动校验根清单版本一致性并输出五类单一事实源按仓核查方向（支持 `--json`） |
| [verify-lint-baseline](.dev-tools/cmd/verify-lint-baseline/README.md) | 多栈严格 Lint 配置基线与定制引导原子 | 递归校验全仓 Rust（`src-tauri/Cargo.toml`）与 TypeScript（`tsconfig.json`/`eslint.config.mjs`）严格 Lint 基线（`LINT-09/10`） |
| [verify-timeout-baseline](.dev-tools/cmd/verify-timeout-baseline/README.md) | 防硬编码超时反模式基线与定制引导原子 | 全仓扫描非测试 Go 与 JS/TS（含 `.mjs`）裸写硬编码超时字面量（`AP-01`） |
| [verify-test-system](.dev-tools/cmd/verify-test-system/README.md) | 测试体系合规元自检原子 | 技术栈无关硬规范（导入隔离 `ISO-01/02/03`、单文件行数上限 `SIZE-01`、模板印记 `TPL-01`、工作流 `CI-01/02`、`.golangci.yml`/密钥/Git/文档树约束） |
| [verify-isolation](.dev-tools/cmd/verify-isolation/README.md) | 底座自隔离与进程树自检原子 | Go 底座并发隔离、目录锁与端口冲突拒绝、参数优先级、孙进程树清零与工作区零污染 |
| [verify-testdata](.dev-tools/cmd/verify-testdata/README.md) | 底座造数契约自检原子 | Go 造数底座确定性字节指纹、`--append` 防重保旧、受保护路径守卫与 `clean` 安全回收 |
| [verify-repro-build](.dev-tools/cmd/verify-repro-build/README.md) | 可复现构建验收原子 | 默认核验 `backend-go` 侧车双独立缓存 SHA-256 逐字节一致与 `--help` 探针 |
| [verify-benchmark](.dev-tools/cmd/verify-benchmark/README.md) | 性能基准与基线回归原子 | 预热 + 多轮采样中位数/P95 绝对耗时阈值与基线 JSON 回归退化双重门禁 |

### 四、按仓定制可运行占位入口（`verify-placeholders`）

已实装项（前端治理、功能/域属性单测、外部服务与鉴权测试、多步数据迁移与损坏样本验证）与不适用项（动态扩展安装）均已按本仓裁剪，仅保留以下待按仓深化落位的 5 项占位入口：

| 占位入口 | 对应主题 | 什么时候翻阅 |
| --- | --- | --- |
| [verify-subprocess-safety](.dev-tools/cmd/verify-subprocess-safety/README.md) | 子进程限流与进程树安全终止 | 为侧车与系统打开命令补齐子进程输出限流与进程树清理专项验证时 |
| [verify-security-policy](.dev-tools/cmd/verify-security-policy/README.md) | 安全策略判定验证 | 为网页图标 SSRF 防护、SVG 清洗与素材路径守卫补齐对抗测试集时 |
| [verify-build-cache](.dev-tools/cmd/verify-build-cache/README.md) | 云端构建缓存配置与同仓互通 | 核对 `ci.yml`、`release-app.yml` 与 `release-cli.yml` 跨栈缓存互通与隔离时 |
| [verify-path-centralization](.dev-tools/cmd/verify-path-centralization/README.md) | 路径与文件名函数化归口（去硬拼接） | 收敛数据/配置/锁文件名入口函数并补齐静态门禁时 |
| [verify-visual-tokens](.dev-tools/cmd/verify-visual-tokens/README.md) | 视觉色号与间距设计令牌化（去硬编码） | 将前端色值与间距收敛为设计令牌并补齐静态门禁时 |

### 五、应用栈与原生 CDP 桌面实机插件原子（[应用验证插件](.dev-tools/general-verification-tools/README.md)）

| 验证原子 | 干嘛的 | 覆盖边界 |
| --- | --- | --- |
| [verify-app-lint](.dev-tools/general-verification-tools/verify-app-lint/README.md) | 前端与 Rust 静态检查插槽 | `tsc`、类型感知 ESLint（禁空 `catch` / 悬空 Promise / 前端治理规则）、Rust `clippy`（严格 `deny` 基线）与 `--rust-test` |
| [verify-app-isolation](.dev-tools/general-verification-tools/verify-app-isolation/README.md) | 真实侧车与桌面双开隔离自检 | 同机双侧车与双桌面并发隔离、目录锁（`FOLDERS_DATA_DIR_IN_USE`）、端口冲突与 `CLI > Env > launch.local.json` 优先级 |
| [verify-app-testdata](.dev-tools/general-verification-tools/verify-app-testdata/README.md) | 业务造数真机端到端验收 | 真实 Go 侧车 WebSocket RPC 核验、冻结异常样本反证与安全回收 |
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

<!-- edm-dep: eucli-run.json @ 95951e034270 -->
