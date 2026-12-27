> 归属：[应用验证插件](../README.md)

# verify-ui-property：界面级随机属性探索

在仓内自隔离会话（`.dev-tools/common/node-cdp/`）中拉起真实 Go 侧车与 Vite 开发服务器（`scripts/dev-web-harness.mjs`），用零外部依赖原生 CDP 驱动无头 Chromium/Edge，按确定性 Mulberry32 伪随机序列连续执行加权交互动作，逐步校验硬不变量。失败时留存最小复现种子、完整动作轨迹与故障截图；全部通过时核验终态截图、端口关闭、哨兵主目录全空与源码工作区零污染。

## 验收项

- 加权随机动作空间：切换收藏类别、搜索与清空、开关分组/设置弹窗、键盘导航按键、视口尺寸切换与页面整页重载；
- 每步硬不变量：类别切换组与搜索框健康挂载、激活类别唯一、无阻塞错误提示、页面 `readyState === 'complete'`、0 控制台错误、0 未捕获异常；
- 收尾核验：终态截图 > 1KB、托管端口关闭、哨兵主目录全空、源码工作区零污染。

## 用法

```powershell
node .dev-tools/general-verification-tools/verify-ui-property/run.mjs
node .dev-tools/general-verification-tools/verify-ui-property/run.mjs --seed 20261210 --steps 24
node .dev-tools/general-verification-tools/verify-ui-property/run.mjs --backend-exe path\to\folders-backend.exe
```

`eucli-run.json` 入口：`atom-ui-property`（归属于 `verify-ui-fast` 与 `verify-instances-local`）。
