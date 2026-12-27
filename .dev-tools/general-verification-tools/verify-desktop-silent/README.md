> 归属：[应用验证插件](../README.md)

# verify-desktop-silent：完整静默实机档桌面验收

把真实应用包复制到仓内自隔离会话（`.dev-tools/common/node-cdp/`）的临时目录，通过 CLI 参数（`--instance`、`--data-dir`、`--cdp-port`、`--fw-launched --fw-action hide`）静默启动真实 Tauri 客户端，并用零外部依赖原生 CDP 与 Win32 进程/窗口探针完成真机运行时硬验收。

## 验收项

1. WebView2 CDP `/json/version` 与应用页面目标就绪；
2. Win32 顶层可见应用窗口为 `0`、`Tauri Window` 隐藏、`MainWindowHandle` 为空或仅指向系统基础设施窗口；
3. `msedgewebview2.exe` 的 `--user-data-dir` 严格位于 `<dataDir>/webview2`，且同时注入的毒化 `WEBVIEW2_USER_DATA_FOLDER` 未被创建；
4. `single-instance.json` 收口在 `<dataDir>/single-instance.json`，哨兵主目录零越界；
5. `window.__TAURI_INTERNALS__`、Go 侧车与主界面就绪，0 控制台错误、0 未捕获异常，留存截图与 JSON 报告；
6. 停机后应用与数据目录残留进程清零、CDP 端口关闭、源码工作区零污染。

## 用法

```powershell
node .dev-tools/general-verification-tools/verify-desktop-silent/run.mjs
node .dev-tools/general-verification-tools/verify-desktop-silent/run.mjs --build-if-missing
node .dev-tools/general-verification-tools/verify-desktop-silent/run.mjs --app-dir dist-app/v5-windows/package
```

`eucli-run.json` 入口：`atom-desktop-silent`（归属于 `verify-instances-local`）。
