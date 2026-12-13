package main

import (
	"fmt"
	"strings"
)

func localizeExternalError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	replacements := [][2]string{
		{"duplicate source item:", "目标分组中已存在同一来源收藏的引用:"},
		{"source item not found:", "找不到来源收藏:"},
		{"target group must be different", "目标分组不能与当前分组相同"},
		{"cannot remove the last non-empty group", "最后一个非空分组不能解散"},
		{"item group mismatch for container", "收藏与收纳夹不在同一分组:"},
		{"container group mismatch:", "收纳夹与指定分组不匹配:"},
		{"container not found:", "收纳夹不存在:"},
		{"group not found:", "分组不存在:"},
		{"item not found:", "找不到收藏:"},
		{"category not found:", "分类不存在:"},
		{"valid http or https url is required", "需要有效的 http 或 https 网址"},
		{"folder path is required", "文件夹路径不能为空"},
		{"file path is required", "文件路径不能为空"},
		{"group name is required", "分组名称不能为空"},
		{"container name is required", "收纳夹名称不能为空"},
		{"groupOrder must include every group exactly once", "分组顺序必须完整包含每个分组且不可重复"},
		{"categoryOrder must include all, folder, url, and file exactly once", "分类顺序必须完整包含 all、folder、url、file 且不可重复"},
	}
	for _, pair := range replacements {
		if idx := strings.Index(msg, pair[0]); idx >= 0 {
			suffix := strings.TrimSpace(msg[idx+len(pair[0]):])
			if suffix == "" {
				return pair[1]
			}
			return fmt.Sprintf("%s %s", pair[1], suffix)
		}
	}
	return msg
}
