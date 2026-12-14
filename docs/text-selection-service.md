> 归属：[文档总索引](README.md)

# 划词动作服务提供说明（`text-selection.actions@1.0.0`）

`folders` 作为 FastWindow 业务服务提供方，实现了 `text-selection.actions` 协议 `1.0.0` 版本，供任何遵循该协议的消费方直连调用。

## 静态声明与连接方式

- 应用包在 `fw-app.json` 同级发布静态声明 `fw-capabilities.json`（`schemaVersion: "1.0.0"`，声明 `text-selection.actions@1.0.0`）。
- 仅宿主控制的 `POST /control` 通道响应 `getServiceConnection` 请求，返回由 `folders-backend` 独立监听的回环 HTTP 服务地址与会话级 Bearer 令牌；该通道与宿主控制通道、桌面内部 WebSocket 以及用户外部控制 API（`/api/v1/`）彻底隔离。
- 后台未就绪时立即返回 `FW_APP_SERVICE_NOT_READY`，不支持的协议或版本返回 `FW_APP_SERVICE_UNAVAILABLE`。

## 已实现动作：`add-collection`

| 参数 | 类型 | 必填 | 取值来源与约束 |
| --- | --- | --- | --- |
| `target` | `string` | 是 | `selectionParam`，接收选中文本（`url` 片区须为合法 `http`/`https` 链接，`folder`/`file` 片区须为非空路径） |
| `categoryId` | `string` | 是 | 静态选项：`folder`（文件夹）、`url`（网址）、`file`（文件） |
| `groupId` | `string` | 是 | 动态选项，`dependsOn: ["categoryId"]`，支持 `search` 过滤与 `cursor`/`limit` 分页；片区未确定时拒绝查询（`MISSING_DEPENDENCY`），片区变更后旧分组失效 |

动作声明在 `output.schema` 中完整给出了结构化输出 JSON Schema（包含必填字段 `itemId`、`name`、`categoryId`、`groupId` 与 `target` 对象）。成功执行后将收藏写入当前数据目录、触发桌面界面实时刷新（并在 `url` 片区入队网页标题与图标后台补全），返回 `status: "completed"`、可选 `text` 摘要与符合该 Schema 的结构化 `data`。

<!-- edm-dep: fw-capabilities.json @ a56e931afa64 -->
