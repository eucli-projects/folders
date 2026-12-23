package command

var guides = map[string]string{
	"guide": `folders-cli guide <主题>
  concept      CLI 与 Folders 的分工
  connection   在本机建立连接和切换实例
  collection   收藏录入、筛选、排序、导入和搜索
  group        分组顺序、整组复制与四分类同构
  container    收纳夹、成员与跨组操作
  layout       坐标定位、位置交换、留白保留与快照导入导出
  changes      受保护的更新、--force 与自动化`,
	"guide/concept": `Folders 管理数据，CLI 只连接运行中的 Folders。退出 Folders 后 CLI 不会拉起后台。
命令只管理收藏记录。移除记录不删除原始文件，也不能执行任何本机目标。
help、guide、version 和连接配置都可离线使用。`,
	"guide/connection": `在 Folders 设置 → 外部控制访问中启用服务、选择端口并生成 Key。保存后检查运行状态。
复制 Key，使用 folders-cli config set --port 18766 --key-file - 从标准输入读取；也可以用 --key <值>。
用 folders-cli health 验证。连接失败检查运行状态和端口，鉴权失败请重新同步 Key。
一份配置连接一个实例，默认配置在可执行文件旁。用 --config <路径> 显式切换；--port 与 --key 只覆盖本次调用。
配置含明文 Key，请限制文件访问，切勿上传。`,
	"guide/collection": `四个分类（all、folder、url、file）完全同构，均支持原生增删改查、分组、收纳夹与布局。
分组与收纳夹均支持直接传名称或 ID，并支持短参数（-c 分类、-g 分组、-k 收纳夹、-i ID、-n 名称、-t 类型）。
新增并直接入夹：item add -c url -g 资源 -k 教程 -u https://example.com -n 示例；
在「全部」分类直接新增：item add -c all -g 全部 -u https://example.com 或 item add -c all -g 全部 -t folder -p D:\Projects。
跨分类导入副本：item import -s url -i <ID1,ID2> -c all -g 全部 [-k <收纳夹>]（独立副本，互不影响）。
筛选与列表：item list 可省略 -c 跨全部分类列出；-k <夹名|ID|none> 可按收纳夹或仅桌面项筛选。
搜索：item search <关键词> 支持按名称、路径/网址、分组名和收纳夹名匹配；搜索 - 开头内容可用 -- 结束选项解析（如 item search -- -api）。
排序与批量：item move/copy/remove 的 --id 支持逗号分隔批量处理；item reorder 设置完整顺序。`,
	"guide/group": `四个分类（all、folder、url、file）各自独立管理分组与条目，行为完全一致。
group add -c all -n 学习 可为“全部”新建一组；item add/update/remove/move/copy 均直接支持 -c all。
整组复制：group copy -s url --source-group 资源 -c all 可将来源分类整组连同收纳夹、成员及坐标留白复制到目标分类，生成独立副本，不改动原分类。
解散分组时条目转入剩余首组。最后一个非空分组不能解散。`,
	"guide/container": `全部、文件夹、网址和文件四个分类均支持收纳夹。container add -c all -g 资源 -n 教程。
container put/extract 支持逗号分隔的 --item 批量移入/移出；container move/copy 可将收纳夹及全部成员整夹移动或复制到目标组。
container list/get 可省略 -c 跨分类定位，名称唯一时直接传名称即可；remove 解散收纳夹并保留收藏。`,
	"guide/layout": `全部 4 个分类（all、folder、url、file）、桌面收纳夹及夹内成员均支持 X/Y 坐标（范围 0..2000，留空即自动排列）。
单个定位：layout set -c url -g 资源 -i <ID> -x 3 -y 1 -f；夹内成员可加 -k <收纳夹> 或直接传成员 ID。
批量定位：layout set -c url -g 资源 --items "id1=0:0,container:c1=2:0,id2=4:1" -f（支持 JSON 数组及 --file <路径|->，全批原子生效，未提及的图标保持原位）。
冲突与交换：默认 --on-conflict error 检测占位并原子拒绝；--on-conflict swap 与占位对象互换；也可用 layout swap -c url -g 资源 --a <ID1> --b <ID2> -f。
坐标查询：layout get -c url -g 资源 查看整组坐标；加 -x 2 -y 1 查询指定位置是否被占用；传 -i <ID> 查看单个对象坐标。
快照管理：layout export [-c 分类] [-g 分组] [-k 收纳夹|none] [-o layout.json]；layout import --file layout.json -f 导入坐标；layout restore --file layout.json -f 恢复坐标、空位与顺序。
布局保留：group copy 默认保留源组桌面与夹内坐标及空间留白（--keep-layout false 可关闭）；item/container 的 move/copy/import 也支持 --keep-layout 或 -x/-y。`,
	"guide/changes": `查询或写入成功时返回 64 位 version。修改、移除、重排和移动需提交 --expected-version（支持完整值或 8 位以上前缀），版本不符返回 409。
人工交互或单步脚本确认直接覆盖最新状态时，可改用 -f / --force 自动获取当前版本（不能与 --expected-version 同时使用）。
--json（-j）成功写 stdout，失败写 stderr。检查退出码、ok、operation、id、data、version 和 error。`,
}
