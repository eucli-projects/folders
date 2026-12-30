> 归属：[文档总索引](README.md)

# 开发、构建与测试

本应用采用 Tauri v2（Rust）+ React/Vite（pnpm）+ Go sidecar + 独立 `folders-cli` 架构，治理底座对齐 `eucli-repo-base@0.1.0` 与 `eucli-test-base@0.8.0`。完整脚本清单以 `package.json` 为准，应用声明以 `fw-app.json` 为准。

如需自定义输出目录或多实例并行调试，先看 [dev/README.md](../dev/README.md) 与 [launch/README.md](../launch/README.md)。

## 常用开发与构建入口

```powershell
pnpm run tauri:dev           # 开发启动（前端端口按 launch/launch.local.json 对齐）
pnpm run build:backend       # 编译 Go sidecar
pnpm run build:ui            # backend + vite + resources
pnpm run build:app:dev       # 装配开发态程序目录
pnpm run build:app           # 装配正式态程序目录
pnpm run apps:version:check  # 校验版本号一致性
```

## 自动化验证

本地与云端共享同一套基于仓根 `eucli-run.json` 的动作清单，既可以通过 `eucli-run` 调用，也可以直接通过 `.dev-tools/cmd/run-actions` 执行：

| 命令 | 用途 |
| --- | --- |
| `go -C .dev-tools run ./cmd/run-actions --root .. --list` | 查看全部可用动作名 |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-static` | 静态门禁：四 Go 模块 Lint + TS/ESLint/Rust Clippy + 密钥扫描 + 文档一跳门禁 + SSOT/Lint/Timeout 基线 + 测试体系元自检 + 版本一致性 |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-unit` | 全量单测与属性测试（`.dev-tools` Go 自测、后端 Go、CLI 与联测、Rust、构建脚本、Vitest、布局分组、域属性、造数器与应用插件离线单测） |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-fast` | 本地快速闭环：`verify-static` → `verify-unit` |
| `go -C .dev-tools run ./cmd/run-actions --root .. dev-preview` | 一键拉起本地隔离桌面预览实例（详情见 [.dev-tools/dev-preview/README.md](../.dev-tools/dev-preview/README.md)） |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-instances` | 默认经 `ci-route` 路由到云端 CI 执行实机全链路验收（未提交/未推送时拦截并提示） |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-instances-local` | 本机兜底：Go 底座自检、可复现构建、基准与占位引导 + 真实侧车/桌面隔离、业务造数真机 RPC、无头原生 CDP 界面与属性探索、静默桌面实机 |
| `go -C .dev-tools run ./cmd/run-actions --root .. package` | 正式编译并装配 Windows 商店基础成品包（zip） |
| `go -C .dev-tools run ./cmd/run-actions --root .. ci-status` | 查看最近 5 次云端 CI 运行状态（`gh run list --limit 5`） |
| `go -C .dev-tools run ./cmd/run-actions --root .. ci-watch` | 每 30 秒轮询跟踪云端 CI 直到结束并透传退出码（`gh run watch --interval 30 --exit-status`） |
| `eucli-run run folders verify-all` | 默认路由到云端 CI 执行全量闭环（复用已有结果或按 30 秒间隔接管） |
| `eucli-run run folders verify-all-local` | 本机兜底：全量闭环（`verify-static` → `verify-unit` → `verify-instances-local`） |
| `eucli-run run folders testdata-list` | 查看业务测试数据生成器预设与主题清单 |

底层 `atom-*` 原子只做一件事、可独立直调；上层 `verify-*` 仅按动作名引用并自由叠层编排（支持顺序与 `--parallel` 有界并行），真实动作与契约以 `eucli-run.json` 为准。各工具的参数、用法与细节见对应说明：

- [开发工具总览](../.dev-tools/README.md)
- [本地隔离预览启动器](../.dev-tools/dev-preview/README.md)
- [零依赖共享支撑底座](../.dev-tools/common/README.md)
- [默认云端 CI 路由器](../.dev-tools/cmd/ci-route/README.md)
- [应用验证插件与封装入口](../.dev-tools/general-verification-tools/README.md)
- [业务测试数据生成器](../.dev-tools/eucli-testdata/README.md)

## Windows 云端 CI 与分支协作流

仓库通过 [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) 在 GitHub Actions `windows-latest` 上运行薄外壳云端验证（直接调用 `go -C .dev-tools run ./cmd/run-actions --root ..`）：

- **云端全链路自动执行**：`verify-static` → `verify-unit` → `package`（Windows 正式编译、元数据核验与成品 zip 打包）→ `verify-instances-local`（`runner.os == 'Windows'`，避免触发 `ci-route` 防递归守卫）→ 上传 14 天构建产物 `folders-windows`。同时由独立轻量工作流 [`.github/workflows/doc-check.yml`](../.github/workflows/doc-check.yml) 调用 `eucli-doc-manager` 共享可复用工作流快速完成严格文档体检（纯 `**/*.md` 文档变更自动跳过重型 `ci.yml`）。

推荐日常协作流程：

```powershell
# 1. 基于最新 main 开独立特性分支（多分支空间下统一在 worktrees/ 中开发）
git switch -c feat/your-feature

# 2. 本地跑完 verify-fast 后推分支并创建 PR，自动触发云端 Windows CI 全检与打包
git push -u origin feat/your-feature
gh pr create --base main --head feat/your-feature
go -C .dev-tools run ./cmd/run-actions --root .. ci-status
go -C .dev-tools run ./cmd/run-actions --root .. ci-watch
```

<!-- edm-dep: package.json @ b3aec94c9fa9 -->
<!-- edm-dep: fw-app.json @ a56e931afa64 -->
<!-- edm-dep: eucli-run.json @ 194136152d64 -->
