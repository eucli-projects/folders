> 归属：[应用验证插件](../README.md)

# verify-app-testdata：业务造数真实侧车端到端验收

把 `folders` 业务测试数据生成器（`.dev-tools/eucli-testdata/`）生成的数据灌入仓内自隔离会话（`.dev-tools/common/node-cdp/`），拉起真实编译的 `folders-backend.exe` 与 Vite 轻量托管实例（`scripts/dev-web-harness.mjs`），经真实 WebSocket RPC 逐项核验分类、分组、条目、容器、聚合视图、壁纸与图标素材；再用冻结异常样本对真实侧车做反证，最后验证 `clean` 的安全回收、哨兵主目录全空与源码工作区零污染。

## 验收流程

1. 现场编译最新 `backend-go` 侧车到隔离临时目录；
2. 向隔离会话的 `data` 目录依次生成 `showcase` 预设并追加 `custom-inject` 定向标记；
3. 拉起 `dev-web-harness`，轮询 `/__folders_dev_endpoint` 获取真实侧车地址与会话令牌，通过真实 WebSocket RPC 逐项核验 `collections.health`、`collections.category.get`（`folder`/`url`/`file`/`all`）、`collections.desktop.wallpaper.deck` 与 PNG 素材文件头；
4. 回收托管进程并确认监听端口关闭；
5. 用 `corrupt-and-legacy` 生成 `future-version`、`corrupt-data`、`corrupt-migrations` 三个变体，逐一验证真实侧车显式拒绝且不静默改写损坏字节，并验证 `eucli-testdata clean` 拒绝非生成器目录、安全回收生成器目录；
6. 核验哨兵主目录零越界与源码工作区零污染。

## 用法

```powershell
node .dev-tools/general-verification-tools/verify-app-testdata/run.mjs
node --test ".dev-tools/general-verification-tools/verify-app-testdata/**/*.test.mjs"
```

`eucli-run.json` 入口：`atom-app-testdata`（归属于 `verify-instances-local`）。
