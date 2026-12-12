> 归属：[长期验证原子](../README.md)

# verify-ui-light：轻量快检档界面验收

通过 `eucli-inst` 托管真实 `folders-backend.exe` 与 Vite 开发服务器，再用无头 `playwright-cli` 驱动真实页面，完成主界面就绪、分类切换、分组创建与刷新持久化回环。所有运行数据落在租约隔离目录，结束后硬核验零污染与租约回收。

## 运行方式

在仓库根执行：

```text
node .dev-tools/general-verification-tools/verify-ui-light/run.mjs
```

脚本默认在 `os.tmpdir()` 现场执行 `go -C backend-go build` 编译最新后台，并在 `finally` 中清理临时目录；已有后台可执行文件时用 `--backend-exe <path>` 复用。

| 参数 | 说明 |
| --- | --- |
| `--backend-exe <path>` | 复用指定后台可执行文件，跳过现场编译 |
| `-h` / `--help` | 打印中文用法并以退出码 `0` 退出 |

## 外层核验

1. `eucli-inst run --manifest launch/eucli-inst.toml` 退出码为 `0`，输出包含 `protect: clean`；
2. `eucli-inst ls --json` 中不再出现本次租约，确认彻底回收；
3. 证据目录存在 `ui-light-verified.png`（大于 1KB）与 `verify-ui-light.report.json`（`ok: true`）。

## 内层核验

内层以 `EUCLI_INST_EVIDENCE_DIR` 为工作目录运行无头 `playwright-cli`，会话名由 `EUCLI_INST_LEASE_ID` 派生，`finally` 必执行 `close`：

1. `GET /__folders_dev_endpoint` 返回 200、`Cache-Control: no-store`，`url` 为 `ws://127.0.0.1:`、`token` 非空、`dataDir` 与 `EUCLI_INST_DATA_DIR` 同址；
2. 以 `1280×800` 视口打开页面并安装 `error` / `unhandledrejection` 监听；
3. 等待收藏类别切换组、搜索框与设置按钮就绪，且无错误横幅；
4. 切换收藏类别，打开分组管理弹窗创建 `烟测分组-01`，并在分组选择器中选中；
5. `reload` 后重新安装异常监听，断言 `烟测分组-01` 依然存在且可再次选中；
6. 在设置中启用外部控制，验证空 Key 禁止保存、生成后隐藏，使用租约专用测试值及独立端口保存；生成值不写入报告。
7. 在「全部」创建并切换分组，调用本次构建的真实 CLI 读取新组、添加网址和引用；不刷新页面直接检查图标，切换另一组后独立选图并由 CLI 核对两个引用。
8. 重载核对分组记忆和图标，在设置关闭外部访问，验证 CLI 报告服务不可用。
9. 用租约内独立网页样本验证连续粘贴、中文标题与标签图标、头像不可自动应用、批量补图、手选头像和单独更新名称/图标。测试不联网、不修改系统剪贴板。
10. 验证设置反馈浮于弹窗上方；按顺序释放 3 个独立网页响应，从 0/3 到完成仅更新同一悬浮节点。逐步对照基准图标和网格矩形、原焦点、鼠标穿透及完成后自动消失。
11. `console error`、页面未捕获异常与未处理 Promise 拒绝均为 0，保存截图与报告。

所有等待都是带上限超时与失败诊断的条件轮询，不使用盲目 `sleep`。

## 隔离与回收

- 动态 `web`、`external` 和 `website` 端口与 `data` / `temp` / `logs` / `evidence` 目录全部由 `eucli-inst` 租约提供；
- `[protect] git_clean = true` 要求运行前后 Git 工作区保持不变；
- 无头浏览器、Vite 与后台进程树由 `eucli-inst` 托管回收，外层再以 `ls --json` 复核；
- 截图与报告留在独立证据区，便于失败回溯。
