> 归属：[仓库总入口](../README.md)

# folders-cli

独立的本机命令行工具，用于管理运行中的 Folders 收藏集。支持全部四个同构分类（全部、文件夹、网址、文件）的分组、收藏、收纳夹与布局管理；不负责启动应用、打开目标或操作原始文件。

## 连接与验证

1. 在 Folders 的「设置 → 外部控制访问」启用服务，选定端口、生成或填写 Key 并保存。以界面显示的运行地址为准。服务默认关闭，只监听 `127.0.0.1`。更换数据目录后请检查新目录的外部控制设置。
2. 将复制的 Key 通过标准输入或 `--key-file <路径>` 交给 CLI。下面是 PowerShell 示例，端口按实际设置填写：

```powershell
Get-Clipboard -Raw | folders-cli config set --port 18766 --key-file -
folders-cli health
folders-cli group list --category all
folders-cli item search "文档" --json
```

配置默认保存在可执行文件旁的 `config.json`，其中包含明文 Key，切勿分享或提交。`config show` 仅显示掩码。每份配置对应一个本机实例；支持 `--config` / `FOLDERS_CLI_CONFIG` 切换配置文件，以及 `--port`/`--key`（或 `FOLDERS_CLI_PORT`/`FOLDERS_CLI_KEY`）临时覆盖连接参数（优先级严格为 `CLI > Env > config.json > 默认值`）。修改服务端口或 Key 后，需要更新 CLI 连接配置。

## 网址名称与图标

添加网址后，Folders 立即保存收藏，再在后台访问网页补全缺失的标题和标签图标。`--name` 指定的名称会保留。添加回执不保证网页信息已就绪；稍后可用 `item get` 查看结果。后台补全也会改变 `version`，连续修改前需读取最新版本。网页无法访问时原网址仍可用，支持在应用内按字段重试。

## 四分类同构、分组与收纳夹

「全部」、「文件夹」、「网址」与「文件」四个分类在底层模型与能力上完全同构，各自独立管理分组、收藏、收纳夹与布局；「全部」支持混合存放文件夹、网址与文件三种类型（路径收藏使用 `--type folder|file`，网址可直接使用 `--url`）。使用 `item import -s <来源分类> -i <ID> -c all -g <组>` 或 `group copy -s <分类> --source-group <组名或ID> -c all` 可将其他分类的条目或整组（含收纳夹与坐标留白）复制导入到目标分类，生成独立副本且不影响原分类。解散分组时，内容移入剩余首组；最后一个非空分组不能解散。

分组与收纳夹参数均支持直接传 ID 或名称；常用参数提供短写（`-c` 分类、`-g` 分组、`-k` 收纳夹、`-i` ID、`-n` 名称、`-t` 类型、`-j` JSON、`-f` 自动匹配最新版本），并支持 `--` 结束选项解析及逗号分隔的批量操作。`folders-cli guide` 列出分主题说明，`folders-cli <命令> --help` 查询参数。修改或移除前，可提交查询返回的 `version`（支持完整值或 8 位以上前缀）作为 `--expected-version`，或在人工单步确认覆盖时改用 `-f` / `--force`；版本冲突时重新核对目标。自动化调用可用 `--json`，成功写 stdout，失败写 stderr，退出码见 `--help`。

## 坐标定位与布局管理

`layout` 命令组覆盖全部四个分类（`all`、`folder`、`url`、`file`）、桌面图标、收纳夹及夹内成员的 X/Y 网格坐标（有效范围 `0..2000`）：

- **单个/批量定位**：`layout set -c url -g 资源 -i <ID> -x 3 -y 1 -f`，或 `--items "id1=0:0,container:c1=2:0"` / `--file placements.json` 一次性提交多个目标坐标；整批校验越界、重复与占位，保证原子生效，未指定的图标保持原位。
- **冲突处理与交换**：默认 `--on-conflict error` 拒绝占位冲突；可传 `--on-conflict swap` 交换位置，或使用 `layout swap -c url -g 资源 --a <ID1> --b <ID2> -f`。
- **坐标查询与快照**：`layout get` 支持按分组/收纳夹列出、按 `-i` 查单条或按 `-x`/`-y` 查占位；`layout export [-o layout.json]` 导出快照，`layout import --file layout.json -f` 导入指定坐标，`layout restore --file layout.json -f` 恢复坐标与顺序（未在快照中的图标保持原位）。
- **布局保留**：`group copy` 默认保留原始桌面与夹内坐标及空间留白（可传 `--keep-layout false` 关闭）；`item` 与 `container` 的 `move`/`copy`/`import` 也支持 `--keep-layout` 或 `-x`/`-y`。

## 构建与验证

从完整仓库根目录运行（需要 Go 1.22 或更高版本）：

```sh
pnpm run build:cli
go -C cli test ./...
go -C backend-go test -tags integration -run TestCLIWithFolders ./...
```

构建输出为 `cli/folders-cli.exe`，可单独分发。集成测试启动隔离的本机测试服务，与正式收藏数据无关。
