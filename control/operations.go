// Package control defines the public wire contract; neither side imports the other executable.
package control

import (
	"fmt"
	"slices"
	"strings"
)

const BasePath = "/api/v1/"
const DefaultPort = 18766

type Mode uint8

const (
	Read Mode = iota
	Create
	Change
)

// Required and Optional contain public flag names. HTTP and CLI use the same allowlist.
type Operation struct {
	Path     string
	Mode     Mode
	Required string
	Optional string
	Summary  string
}

var Operations = []Operation{
	{"health", Read, "", "", "检查连接与数据服务"},
	{"category/list", Read, "", "", "按显示顺序列出分类"},
	{"category/reorder", Change, "order", "", "设置完整分类顺序（逗号分隔）"},
	{"group/list", Read, "category", "", "列出分类下的分组"},
	{"group/get", Read, "category id", "", "查看分组"},
	{"group/add", Create, "category name", "", "新建分组"},
	{"group/rename", Change, "category id name", "", "修改分组名称"},
	{"group/reorder", Change, "category order", "", "设置完整分组顺序（逗号分隔）"},
	{"group/remove", Change, "category id", "", "解散分组，内容转入剩余首组"},
	{"item/list", Read, "category", "group", "列出收藏，可按组筛选"},
	{"item/search", Read, "query", "category group", "按名称或目标搜索，默认跨三个来源分类"},
	{"item/get", Read, "category id", "", "查看收藏"},
	{"item/add", Create, "category group", "name path url", "添加收藏，网址用 --url，文件及文件夹用 --path"},
	{"item/update", Change, "category id", "name path url", "仅更新指定字段"},
	{"item/remove", Change, "category id", "", "移除收藏及关联引用，不操作磁盘目标"},
	{"item/move", Change, "category id group", "", "在分类内移到目标组"},
	{"item/copy", Create, "category id group", "", "在分类内复制到目标组"},
	{"container/list", Read, "category", "group", "列出收纳夹"},
	{"container/get", Read, "category id", "", "查看收纳夹及成员"},
	{"container/add", Create, "category group name", "", "新建收纳夹"},
	{"container/rename", Change, "category id name", "", "修改收纳夹名称"},
	{"container/remove", Change, "category id", "", "解散收纳夹，成员回到桌面"},
	{"container/put", Change, "category id item", "", "将同组收藏 --item 移入收纳夹 --id"},
	{"container/extract", Change, "category id item", "", "从指定收纳夹移出收藏"},
	{"all-view/list", Read, "", "group", "列出全部视图中的引用"},
	{"all-view/add", Create, "group source id", "", "将来源分类 --source 的收藏 --id 加入全部分组"},
	{"all-view/remove", Change, "id", "", "只移除一条引用（用引用 ID）"},
}

func Lookup(path string) (Operation, bool) {
	for _, op := range Operations {
		if op.Path == path {
			return op, true
		}
	}
	return Operation{}, false
}

func (op Operation) Fields() (required, optional []string) {
	required, optional = strings.Fields(op.Required), strings.Fields(op.Optional)
	if op.Mode == Change {
		required = append(required, "expected-version")
	}
	return
}

type Args map[string]string

func (op Operation) Validate(a Args) error {
	required, optional := op.Fields()
	for _, name := range required {
		if strings.TrimSpace(a[name]) == "" {
			return fmt.Errorf("%s 缺少 --%s", op.Path, name)
		}
	}
	for name, val := range a {
		if !slices.Contains(required, name) && !slices.Contains(optional, name) {
			return fmt.Errorf("%s 不支持 --%s", op.Path, name)
		}
		if strings.TrimSpace(val) == "" {
			return fmt.Errorf("--%s 不能为空", name)
		}
	}
	category := a["category"]
	if category != "" && category != "folder" && category != "url" && category != "file" && category != "all" {
		return fmt.Errorf("无效的分类 %q", category)
	}
	if category == "all" && (strings.HasPrefix(op.Path, "container/") || op.Path == "item/add" || op.Path == "item/update" || op.Path == "item/remove") {
		return fmt.Errorf("全部视图使用 all-view 管理引用，不能执行 %s", op.Path)
	}
	if op.Path == "item/add" || op.Path == "item/update" {
		target, other := "path", "url"
		if category == "url" {
			target, other = other, target
		}
		if a[other] != "" {
			return fmt.Errorf("分类 %s 不支持 --%s", category, other)
		}
		if a[target] == "" {
			if op.Mode == Create {
				return fmt.Errorf("请指定 --%s", target)
			}
			if a["name"] == "" {
				return fmt.Errorf("请指定 --%s 或 --name", target)
			}
		}
	}
	if op.Path == "item/search" && category == "" && a["group"] != "" {
		return fmt.Errorf("按组搜索需指定 --category")
	}
	if op.Path == "all-view/add" && !slices.Contains([]string{"folder", "url", "file"}, a["source"]) {
		return fmt.Errorf("--source 只接受 folder、url 或 file")
	}
	return nil
}
