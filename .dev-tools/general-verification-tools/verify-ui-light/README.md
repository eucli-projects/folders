> 归属：[应用验证插件](../README.md)

# verify-ui-light：轻量快检档界面自动化验收

在仓内自隔离会话（`.dev-tools/common/node-cdp/`）中编译并拉起真实 Go 侧车、Vite 开发服务器（`scripts/dev-web-harness.mjs`）与本机确定性测试站点（`website.mjs`），用零外部依赖原生 CDP 驱动无头 Chromium/Edge 完成完整前端交互、真实 CLI 联调与持久化验收。

## 验收项

1. 开发桥接端点 `/__folders_dev_endpoint` 协议与数据目录隔离核验；
2. 分类切换、分组创建、选中与页面重载持久化；
3. 外部控制设置、真实 `folders-cli` 联调、实时刷新、全部分组/收纳夹隔离与关闭回环；
4. 网址连续粘贴、部分失败补全、标签图标优先、手选头像与单项重取；
5. 悬浮 Toast 居中几何、原位更新、自动消失与零布局位移；
6. 桌面与收纳夹方向键选中、空格打开与四角起点持久化；
7. 多分组编辑弹窗行高与滚动验收；
8. 四分类切换记忆与「全部」桌面/收纳夹内图标编辑同步；
9. 批量二进制图标预加载与跨分组零网络秒切；
10. 自由网格空位定位、单格对调、Ctrl 合并、跨面拖出收纳夹与停留展开松开 Ctrl 精确落位持久化；
11. 0 控制台错误、0 未捕获异常、截图 > 1KB、监听端口关闭、哨兵主目录全空与源码工作区零污染。

## 用法

```powershell
node .dev-tools/general-verification-tools/verify-ui-light/run.mjs
node .dev-tools/general-verification-tools/verify-ui-light/run.mjs --backend-exe path\to\folders-backend.exe
```

`eucli-run.json` 入口：`atom-ui-light`（归属于 `verify-ui-fast` 与 `verify-instances-local`）。
