package command

import (
	"errors"
	"fmt"
	"strings"

	control "fast-window-folders-control"
)

func isSection(name string) bool {
	if name == "config" {
		return true
	}
	for _, op := range control.Operations {
		if strings.HasPrefix(op.Path, name+"/") {
			return true
		}
	}
	return false
}

const rootHelp = `folders-cli <命令> [操作] [选项]
  config     连接配置 set / show / path / clear
  health     检查连接
  category   分类与显示顺序
  group      分组管理与整组复制（支持全部四个分类）
  item       收藏查询、增改、导入、移动、复制与排序（支持全部四个分类）
  container  收纳夹与成员（支持全部四个分类、跨组移动/复制）
  layout     桌面与收纳夹坐标定位、交换、查询及快照导入导出
  guide      分主题指南；version 显示版本

示例：folders-cli item list -c all -g 全部
      folders-cli item add -c all -g 全部 --type folder -p D:\Projects -n 项目
      folders-cli layout set -c url -g 资源 -i <ID> -x 3 -y 1 -f
      folders-cli group copy -s url --source-group 资源 -c all
运行 folders-cli <命令> --help 查看参数。`

const flagsHelp = `连接：--config <路径>  --host 127.0.0.1  --port <端口>  --key <Key>  --key-file <路径|->
通用：--json(-j)  --force(-f)  --help(-h)  --version(-v)  --（结束选项解析）
短参：-c category  -g group  -i id  -n name  -t type  -u url  -p path  -q query  -k container  -s source  -e expected-version  -x x  -y y  -o output
分类：all | folder | url | file；类型：folder | url | file；分组/收纳夹支持 ID 或名称；批量操作支持逗号分隔 ID
文本：--name/--path/--url/--query/--order/--container/--source-group/--items/--data 可改用 --字段-file <路径|->（layout set/import/restore 支持简写 --file <路径|->），- 代表标准输入。
退出码：0 成功，2 用法，3 配置/连接，4 服务拒绝/业务失败。`

const configHelp = `folders-cli config set [--port <端口>] [--key <Key> | --key-file <路径|->]
folders-cli config show | path | clear
示例：folders-cli config set --port 18766 --key-file -
clear 仅重置所选连接，不修改 Folders。`

func help(path string) (string, error) {
	switch path {
	case "", "help":
		return rootHelp + "\n" + flagsHelp, nil
	case "config", "config/show", "config/path", "config/set", "config/clear":
		return configHelp + "\n" + flagsHelp, nil
	case "version":
		return "folders-cli --version", nil
	case "guide":
		return guides["guide"] + "\n" + flagsHelp, nil
	}
	if strings.HasPrefix(path, "guide/") {
		text, ok := guides[path]
		if !ok {
			return "", errors.New("未知主题，运行 folders-cli guide 查看目录")
		}
		return text, nil
	}
	var lines []string
	for _, op := range control.Operations {
		if op.Path != path && !strings.HasPrefix(op.Path, path+"/") {
			continue
		}
		lines = append(lines, formatOperationUsage(op))
	}
	if len(lines) == 0 {
		return "", fmt.Errorf("未知命令 %s", path)
	}
	return strings.Join(lines, "\n") + "\n" + flagsHelp, nil
}

func formatOperationUsage(op control.Operation) string {
	fields, optional := op.Fields()
	usage := "folders-cli " + strings.ReplaceAll(op.Path, "/", " ")
	for _, k := range fields {
		if k == "query" && op.Path == "item/search" {
			usage += " [<关键词> | --query <值>]"
			continue
		}
		if k == "expected-version" {
			usage += " (--expected-version <值> | --force)"
			continue
		}
		usage += " --" + k + " <值>"
	}
	for _, k := range optional {
		usage += " [--" + k + " <值>]"
	}
	return usage + "\n  " + op.Summary
}
