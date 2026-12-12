package command

var guides = map[string]string{
	"guide": `folders-cli guide <主题>
  concept      CLI 与 Folders 的分工
  connection   在本机建立连接和切换实例
  collection   收藏录入、筛选和搜索
  group        分组顺序与全部视图
  container    收纳夹与成员
  changes      受保护的更新与自动化`,
	"guide/concept": `Folders 管理数据，CLI 只连接运行中的 Folders。退出 Folders 后 CLI 不会拉起后台。
命令只管理收藏记录。移除记录不删除原始文件，也不能执行任何本机目标。
help、guide、version 和连接配置都可离线使用。`,
	"guide/connection": `在 Folders 设置 → 外部控制访问中启用服务、选择端口并生成 Key。保存后检查运行状态。
复制 Key，使用 folders-cli config set --port 18766 --key-file - 从标准输入读取；也可以用 --key <值>。
用 folders-cli health 验证。连接失败检查运行状态和端口，鉴权失败请重新同步 Key。
一份配置连接一个实例，默认配置在可执行文件旁。用 --config <路径> 显式切换；--port 与 --key 只覆盖本次调用。
配置含明文 Key，请限制文件访问，切勿上传。`,
	"guide/collection": `先用 group list --category url 查看分组 ID，再用 item add --category url --group default --url https://example.com --name 示例。
分类 folder 与 file 对应文件夹和文件，使用 --path。需要传入特殊字符时可用 --path-file、--url-file 或 --name-file。
item search 文档 按名称或目标搜索三个来源分类。指定 --category 和 --group 可限定范围。`,
	"guide/group": `每个分类独立管理分组。group add --category all --name 学习 可为“全部”新建一组。
用 all-view add --group <组ID> --source url --id <来源ID> 添加图标；all-view list --group <组ID> 返回引用 ID。
同一来源可出现在多个组。移除一个引用不会修改原收藏。移动或复制引用用 item move/copy --category all。
解散分组时条目转入剩余首组，重复引用保留接收组位置。最后一个非空分组不能解散。
reorder 提交逗号分隔的完整 ID 序列。`,
	"guide/container": `文件夹、网址和文件分类可在各自组内建立收纳夹。container add --category url --group default --name 文档。
用 container put --category url --id <收纳夹ID> --item <收藏ID> --expected-version <版本> 放入同组收藏。
extract 将成员移回桌面；remove 解散收纳夹并保留收藏。`,
	"guide/changes": `查询或写入成功时返回 version。更新、移除、重排和移动使用 --expected-version <版本>，版本不符时请重新查询并核对变更，不要盲目重试。
示例：item get --category url --id <ID> --json；再用 item update --category url --id <ID> --name 新名 --expected-version <版本>。
--json 成功写 stdout，失败写 stderr。检查退出码、ok、operation、id、data、version 和 error。`,
}
