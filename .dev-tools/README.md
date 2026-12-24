> 归属：[仓库总入口](../README.md)

# .dev-tools：开发工具与分支适配器

本目录存放仓库级长期开发工具与分支适配器配置，与产品源码分离。

## 现有内容

- `adapter.toml`（契约 4）：供 `eucli-cf` 在开分支时读取，按模板 `launch/launch.example.json` 渲染生成当前分支专用的 `launch/launch.local.json`（不进 Git）。配置项语义见 [launch/README.md](../launch/README.md)。
- [ci-route/](ci-route/README.md)：重型验证默认云端 CI 路由器，把 `verify-all`、`verify-instances` 默认路由到 GitHub Actions 云端 CI 并保留 `*-local` 本机兜底。
- [common/localinst/](common/README.md)：纯 Node ESM 仓内自隔离与原生 CDP 共享底座（临时隔离会话、回环端口预占/探测、哨兵主目录守卫、工作区零污染快照、进程树管理与原生 CDP 驱动）。
- [dev-preview/](dev-preview/README.md)：本地隔离桌面预览启动器（按预设灌入测试数据、自动分配 CDP 端口、支持静默启动与退出自动回收）。
- [eucli-testdata/](eucli-testdata/README.md)：纯 Node ESM 测试数据生成器，生成可重复、可核验的 `folders` 数据目录；零第三方依赖，不修改产品源码与依赖清单。
- [general-verification-tools/](general-verification-tools/README.md)：长期验证原子目录，一个工具一个子目录，存放静态检查、密钥扫描、隔离自检、造数验收与界面/桌面自动化脚本；由仓根 `eucli-run.json` 的薄封装按动作名编排。

<!-- edm-dep: .dev-tools/adapter.toml @ 41e586bc405c -->
