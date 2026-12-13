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
	{"group/get", Read, "category id", "", "查看分组（--id 支持分组 ID 或名称）"},
	{"group/add", Create, "category name", "", "新建分组"},
	{"group/rename", Change, "category id name", "", "修改分组名称（--id 支持分组 ID 或名称）"},
	{"group/reorder", Change, "category order", "", "设置完整分组顺序（逗号分隔，支持 ID 或名称）"},
	{"group/remove", Change, "category id", "", "解散分组，内容转入剩余首组（--id 支持分组 ID 或名称）"},
	{"item/list", Read, "", "category group container", "列出收藏，可按分类、分组（ID/名称）或收纳夹（ID/名称/none）筛选"},
	{"item/search", Read, "query", "category group", "按名称、目标、分组名或收纳夹名搜索，默认跨三个来源分类"},
	{"item/get", Read, "id", "category", "查看收藏（省略 --category 时自动跨分类定位）"},
	{"item/add", Create, "category group", "name path url container", "添加收藏，网址用 --url，文件及文件夹用 --path，可指定 --container 直接入夹"},
	{"item/update", Change, "category id", "name path url", "仅更新指定字段"},
	{"item/remove", Change, "category id", "", "移除收藏及关联引用（--id 支持逗号分隔批量移除），不操作磁盘目标"},
	{"item/move", Change, "category id group", "container", "在分类内移到目标组（--id 支持逗号分隔批量移动，可选 --container 直接入夹）"},
	{"item/copy", Create, "category id group", "container", "在分类内复制到目标组（--id 支持逗号分隔批量复制，可选 --container 直接入夹）"},
	{"item/reorder", Change, "category group order", "container", "设置分组桌面或收纳夹内的对象顺序（逗号分隔完整 ID）"},
	{"container/list", Read, "", "category group", "列出收纳夹（含 all；省略 --category 时跨全部分类列出）"},
	{"container/get", Read, "id", "category group", "查看收纳夹及成员（--id 支持 ID 或名称，省略 --category 时自动定位）"},
	{"container/add", Create, "category group name", "", "新建收纳夹（支持 folder、url、file、all）"},
	{"container/rename", Change, "category id name", "group", "修改收纳夹名称（--id 支持 ID 或名称）"},
	{"container/remove", Change, "category id", "group", "解散收纳夹，成员回到桌面（--id 支持 ID 或名称）"},
	{"container/put", Change, "category id item", "group", "将同组收藏移入收纳夹（--item 支持逗号分隔批量放入）"},
	{"container/extract", Change, "category id item", "group", "从指定收纳夹移出收藏（--item 支持逗号分隔批量移出）"},
	{"container/move", Change, "category id group", "", "将收纳夹及全部成员整夹移动到目标组"},
	{"container/copy", Create, "category id group", "", "将收纳夹及全部成员整夹复制到目标组"},
	{"all-view/list", Read, "", "group container", "列出全部视图中的引用，可按组或收纳夹筛选"},
	{"all-view/add", Create, "group source id", "container", "将来源分类收藏加入全部分组（--id 支持逗号分隔批量添加，可选 --container 直接入夹）"},
	{"all-view/remove", Change, "id", "", "移除全部视图中的引用（--id 支持逗号分隔批量移除，用引用 ID）"},
	{"all-view/move", Change, "id group", "container", "在全部视图中将引用移到目标组（--id 支持逗号分隔批量移动）"},
	{"all-view/copy", Create, "id group", "container", "在全部视图中将引用复制到目标组（--id 支持逗号分隔批量复制）"},
	{"all-view/copy-group", Create, "source source-group", "group name", "将来源分类整组（含收纳夹及成员引用）复制到全部视图，不改动原分类"},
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
			if name == "expected-version" {
				return fmt.Errorf("%s 缺少 --%s（或使用 -f / --force 自动匹配最新版本）", op.Path, name)
			}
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
	if category == "all" && (op.Path == "item/add" || op.Path == "item/update" || op.Path == "item/remove") {
		return fmt.Errorf("全部视图使用 all-view 管理引用，不能执行 %s", op.Path)
	}
	if op.Path == "item/add" || op.Path == "item/update" {
		if err := validateItemTargetArgs(op, category, a); err != nil {
			return err
		}
	}
	if (op.Path == "all-view/add" || op.Path == "all-view/copy-group") && !slices.Contains([]string{"folder", "url", "file"}, a["source"]) {
		return fmt.Errorf("--source 只接受 folder、url 或 file")
	}
	if op.Path == "all-view/copy-group" && a["group"] != "" && a["name"] != "" {
		return fmt.Errorf("不能同时指定 --group 和 --name")
	}
	return nil
}

func validateItemTargetArgs(op Operation, category string, a Args) error {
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
	return nil
}
