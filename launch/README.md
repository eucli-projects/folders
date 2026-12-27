> 归属：[仓库总入口](../README.md)

# launch：启动配置

让同一个 App 在一台机器上同时跑多份、互不干扰。

## 覆盖优先级

所有运行期隔离参数严格遵循 `CLI > Env > launch.local.json > 默认值`，显式传入非法值一律当场报错拒绝启动：

| 项 | CLI 参数 | 环境变量 | `launch.local.json` 字段 | 不写时 |
|---|---|---|---|---|
| 实例名 | `--instance <id>` | `FOLDERS_INSTANCE` | `instance` | 用默认标识 |
| 实例根目录 | `--data-dir <abs>` | `FOLDERS_DATA_DIR` | `dataDir` | 程序本体旁边 |
| 侧车端口 | `--backend-port <0\|1024-65535>` | `FOLDERS_BACKEND_PORT` | `backendPort` | `0`（动态分配） |
| WebView2 CDP 端口 | `--cdp-port <1024-65535>` | `FOLDERS_CDP_PORT` | `cdpPort` | 不开启远程调试 |
| 前端开发端口 | — | — | `devServerPort` | `1435` |

显式指定 `dataDir` 时：
- 应用数据写入 `<dataDir>/data`（Go 侧车持有 `<dataDir>/data/.folders.lock` 排他锁，冲突时以 `FOLDERS_DATA_DIR_IN_USE` 立即失败）；
- WebView2 用户数据收口于 `<dataDir>/webview2`（忽略外部 `WEBVIEW2_USER_DATA_FOLDER`）；
- 单实例状态文件收口于 `<dataDir>/single-instance.json`，不越界写入宿主机系统目录。

## 文件

- `launch.example.json`：示例，进 git。花括号里的是占位，开分支时由 eucli-cf 替换成这个分支的值。
- `launch.local.json`：真正生效的那份，不进 git。开分支时自动生成；手工使用时把示例复制过来，把占位换成实际的值。

## 生效路径

- `pnpm run build:resources`（开发启动与开发构建都会执行）把 `launch.local.json` 复制到开发程序本体旁边；本地没有这份文件时，同时清掉本体旁边残留的旧副本。
- App 启动时只读本体旁边的 `launch.local.json`，再按 `CLI > Env > 文件` 合并生效。
- `pnpm run dev`（vite 配置）与 `pnpm run tauri:dev` 都按 `devServerPort` 对齐前端开发服务器端口。
- 正式发版包从不包含 `launch.local.json`。

## 仓内自隔离与实机验收

所有本地与云端实机验收统一由仓内零依赖公共层 `.dev-tools/common/node-cdp/` 驱动（不依赖外部进程托管服务）：

- [真实侧车与桌面隔离自检（verify-app-isolation）](../.dev-tools/general-verification-tools/verify-app-isolation/README.md)
- [业务造数真机端到端验收（verify-app-testdata）](../.dev-tools/general-verification-tools/verify-app-testdata/README.md)
- [轻量快检档验收（verify-ui-light）](../.dev-tools/general-verification-tools/verify-ui-light/README.md)
- [界面级随机属性探索（verify-ui-property）](../.dev-tools/general-verification-tools/verify-ui-property/README.md)
- [完整静默实机档验收（verify-desktop-silent）](../.dev-tools/general-verification-tools/verify-desktop-silent/README.md)

<!-- edm-dep: launch/launch.example.json @ 41e586bc405c -->
