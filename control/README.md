> 归属：[仓库总入口](../README.md)

# 外部控制协议

仅用于本机收藏管理。桌面后端与命令行各自独立编译，共享对外操作清单和输入约束；不向外部开放内部通信、应用设置、Key 管理或系统目标打开操作。

- 服务根地址为 `http://127.0.0.1:<设置中的端口>/api/v1/`，所有请求（含 `GET health`）均需 `Authorization: Bearer <Key>` 或 `X-API-Key: <Key>`。
- 命令组与操作对应路径。查询用 GET 与查询参数，例如 `GET group/list?category=all`；写入用 POST 与 JSON 字符串字段，例如 `POST group/add` 的请求体为 `{"category":"all","name":"学习"}`。参数按 `folders-cli <命令> --help` 中的名称去掉前缀 `--`。
- 响应以 `ok` 判断结果，`data` 返回数据，`error` 解释失败。涉及并发覆盖的操作要求提交上次查询的 `version`（完整值或 8 位以上前缀）作为 `expected-version`；HTTP 409 表示内容发生变化，重新读取并确认后再操作。切换界面选中分组不会改变这个版本。
- 四个分类（`all`、`folder`、`url`、`file`）完全同构，各自独立维护条目、分组、收纳夹与布局；`item/*`、`group/*`、`container/*`、`layout/*` 均原生支持全部四个分类，并额外提供 `item/import` 与 `group/copy` 将其他分类的收藏或整组以独立副本导入目标分类。分组与收纳夹参数支持直接传 ID 或唯一名称。
- `layout/*`（`get`、`set`、`swap`、`export`、`import`、`restore`）提供桌面与收纳夹内的单条/批量 X/Y 坐标定位（`0..2000`）、占位与越界校验、位置交换、原子批处理及布局快照导入导出；复制/移动/整组复制支持 `--keep-layout` 保留原始坐标和空间留白。

连接、认证和错误处理示例见 [CLI 使用说明](../cli/README.md)。
