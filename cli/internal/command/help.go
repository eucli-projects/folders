package command

import (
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
  group      分组管理（含 all）
  item       收藏查询、增改、移动和复制
  container  收纳夹与成员
  all-view   全部分类的分组引用
  guide      分主题指南；version 显示版本

示例：folders-cli item list --category url --group default --json
      folders-cli item add --category url --group default --url https://example.com
运行 folders-cli <命令> --help 查看参数。`

const flagsHelp = `连接：--config <路径>  --host 127.0.0.1  --port <端口>  --key <Key>  --key-file <路径|->
通用：--json  --help  --version；分类：folder | url | file | all
文本：--name/--path/--url/--query/--order 可改用 --字段-file <路径|->，- 代表标准输入。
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
		return "folders-cli guide [主题名]", nil
	}
	var lines []string
	for _, op := range control.Operations {
		if op.Path != path && !strings.HasPrefix(op.Path, path+"/") {
			continue
		}
		fields, optional := op.Fields()
		usage := "folders-cli " + strings.ReplaceAll(op.Path, "/", " ")
		for _, k := range fields {
			usage += " --" + k + " <值>"
		}
		for _, k := range optional {
			usage += " [--" + k + " <值>]"
		}
		lines = append(lines, usage+"\n  "+op.Summary)
	}
	if len(lines) == 0 {
		return "", fmt.Errorf("未知命令 %s", path)
	}
	return strings.Join(lines, "\n") + "\n" + flagsHelp, nil
}
