// Package control defines the public wire contract; neither side imports the other executable.
package control

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const BasePath = "/api/v1/"
const DefaultPort = 18766
const MaxLayoutCoord = 2000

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
	{"group/copy", Create, "source source-group category", "group name keep-layout on-conflict", "将来源分类整组（含收纳夹、成员及坐标留白）复制到目标分类，不改动原分类"},
	{"item/list", Read, "", "category group container", "列出收藏，可按分类、分组（ID/名称）或收纳夹（ID/名称/none）筛选"},
	{"item/search", Read, "query", "category group", "按名称、目标、分组名或收纳夹名搜索，默认跨全部分类"},
	{"item/get", Read, "id", "category", "查看收藏（省略 --category 时自动跨分类定位）"},
	{"item/add", Create, "category group", "name type path url container x y on-conflict", "添加收藏（支持 folder、url、file、all；all 下路径需指定 --type folder|file，网址可用 --url），可指定 --container 入夹及 --x/--y 坐标"},
	{"item/update", Change, "category id", "name type path url", "仅更新指定字段（all 分类支持 --type 切换目标类型）"},
	{"item/remove", Change, "category id", "", "移除收藏（--id 支持逗号分隔批量移除），不操作磁盘目标"},
	{"item/move", Change, "category id group", "container keep-layout x y on-conflict", "在分类内移到目标组（支持逗号分隔批量移动、--container、--keep-layout 或 --x/--y）"},
	{"item/copy", Create, "category id group", "container keep-layout x y on-conflict", "在分类内复制到目标组（支持逗号分隔批量复制、--container、--keep-layout 或 --x/--y）"},
	{"item/import", Create, "source id category group", "container keep-layout x y on-conflict", "从来源分类复制收藏到目标分类分组（支持批量导入、--container、--keep-layout 或 --x/--y）"},
	{"item/reorder", Change, "category group order", "container", "设置分组桌面或收纳夹内的对象顺序（逗号分隔完整 ID）"},
	{"container/list", Read, "", "category group", "列出收纳夹（含 all；省略 --category 时跨全部分类列出）"},
	{"container/get", Read, "id", "category group", "查看收纳夹及成员（--id 支持 ID 或名称，省略 --category 时自动定位）"},
	{"container/add", Create, "category group name", "x y on-conflict", "新建收纳夹（支持 folder、url、file、all，可选 --x/--y 指定坐标）"},
	{"container/rename", Change, "category id name", "group", "修改收纳夹名称（--id 支持 ID 或名称）"},
	{"container/remove", Change, "category id", "group", "解散收纳夹，成员回到桌面（--id 支持 ID 或名称）"},
	{"container/put", Change, "category id item", "group x y on-conflict", "将同组收藏移入收纳夹（支持逗号分隔批量放入；单条可指定 --x/--y 夹内坐标）"},
	{"container/extract", Change, "category id item", "group x y on-conflict", "从指定收纳夹移出收藏（支持逗号分隔批量移出；单条可指定 --x/--y 桌面坐标）"},
	{"container/move", Change, "category id group", "keep-layout x y on-conflict", "将收纳夹及全部成员整夹移动到目标组（支持 --keep-layout 或 --x/--y）"},
	{"container/copy", Create, "category id group", "keep-layout x y on-conflict", "将收纳夹及全部成员整夹复制到目标组（支持 --keep-layout 或 --x/--y）"},
	{"layout/get", Read, "", "category group container id kind x y", "查询桌面或收纳夹内图标坐标（支持按分类/分组/收纳夹、单个 ID 或 --x/--y 查占位）"},
	{"layout/set", Change, "category", "group container id kind x y items on-conflict", "设置单个或批量图标的 X/Y 坐标（支持全部四个分类、收纳夹及夹内成员；--on-conflict error|swap）"},
	{"layout/swap", Change, "category a b", "group container kind-a kind-b", "交换同一桌面分组或同一收纳夹内两个图标的坐标与顺序"},
	{"layout/export", Read, "", "category group container", "导出布局快照（支持全库、单分类、单分组、仅桌面或单收纳夹）"},
	{"layout/import", Change, "data", "category group container on-conflict missing", "导入布局坐标（未指定的图标保持原位；支持 --on-conflict error|swap、--missing error|skip）"},
	{"layout/restore", Change, "data", "category group container on-conflict missing", "从快照恢复布局与顺序（未在快照中的图标保持原位；--on-conflict error|swap|displace）"},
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

func isValidCategory(category string) bool {
	return category == "folder" || category == "url" || category == "file" || category == "all"
}

func isValidTargetType(targetType string) bool {
	return targetType == "folder" || targetType == "url" || targetType == "file"
}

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
	if category != "" && !isValidCategory(category) {
		return fmt.Errorf("无效的分类 %q", category)
	}
	if op.Path == "item/add" || op.Path == "item/update" {
		if err := validateItemTargetArgs(op, category, a); err != nil {
			return err
		}
	}
	if (op.Path == "item/import" || op.Path == "group/copy") && !isValidCategory(a["source"]) {
		return fmt.Errorf("--source 只接受 all、folder、url 或 file")
	}
	if op.Path == "group/copy" && a["group"] != "" && a["name"] != "" {
		return fmt.Errorf("不能同时指定 --group 和 --name")
	}
	return validateLayoutArgs(op, a)
}

func validateItemTargetArgs(op Operation, category string, a Args) error {
	itemType := strings.TrimSpace(a["type"])
	if itemType != "" && !isValidTargetType(itemType) {
		return fmt.Errorf("--type 只接受 folder、url 或 file")
	}
	if category != "all" {
		if itemType != "" && itemType != category {
			return fmt.Errorf("分类 %s 不支持 --type %s", category, itemType)
		}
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
	return validateMixedCategoryItemArgs(op, itemType, a)
}

func validateMixedCategoryItemArgs(op Operation, itemType string, a Args) error {
	hasPath := a["path"] != ""
	hasURL := a["url"] != ""
	if hasPath && hasURL {
		return fmt.Errorf("不能同时指定 --path 和 --url")
	}
	if itemType == "url" && hasPath {
		return fmt.Errorf("--type url 不支持 --path，请改用 --url")
	}
	if (itemType == "folder" || itemType == "file") && hasURL {
		return fmt.Errorf("--type %s 不支持 --url，请改用 --path", itemType)
	}
	if op.Mode == Create {
		if hasURL {
			return nil
		}
		if hasPath {
			if itemType == "" {
				return fmt.Errorf("分类 all 添加路径收藏请指定 --type folder 或 --type file")
			}
			return nil
		}
		return fmt.Errorf("请指定 --url 或 --path")
	}
	if !hasPath && !hasURL && a["name"] == "" {
		return fmt.Errorf("请指定 --name、--path 或 --url")
	}
	return nil
}

func validateLayoutArgs(op Operation, a Args) error {
	if err := validateCoordPair(a); err != nil {
		return err
	}
	if kl := strings.TrimSpace(a["keep-layout"]); kl != "" {
		if kl != "true" && kl != "false" {
			return fmt.Errorf("--keep-layout 只接受 true 或 false")
		}
		if kl == "true" && a["x"] != "" {
			return fmt.Errorf("不能同时指定 --keep-layout 和 --x/--y")
		}
	}
	if strings.HasPrefix(op.Path, "layout/") {
		for _, field := range []string{"kind", "kind-a", "kind-b"} {
			if k := strings.TrimSpace(a[field]); k != "" && k != "item" && k != "container" {
				return fmt.Errorf("--%s 只接受 item 或 container", field)
			}
		}
	}
	if m := strings.TrimSpace(a["missing"]); m != "" && m != "error" && m != "skip" {
		return fmt.Errorf("--missing 只接受 error 或 skip")
	}
	if err := validateConflictPolicy(op.Path, strings.TrimSpace(a["on-conflict"])); err != nil {
		return err
	}
	return validateLayoutOperationRules(op.Path, a)
}

func validateCoordPair(a Args) error {
	rx, ry := strings.TrimSpace(a["x"]), strings.TrimSpace(a["y"])
	if rx == "" && ry == "" {
		return nil
	}
	if rx == "" || ry == "" {
		return fmt.Errorf("请同时指定 --x 和 --y")
	}
	if err := validateCoordValue("x", rx); err != nil {
		return err
	}
	return validateCoordValue("y", ry)
}

func validateCoordValue(field, raw string) error {
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fmt.Errorf("--%s 必须是整数：%s", field, raw)
	}
	if v < 0 || v > MaxLayoutCoord {
		return fmt.Errorf("--%s 坐标越界：必须在 0 到 %d 之间（收到 %d）", field, MaxLayoutCoord, v)
	}
	return nil
}

func validateConflictPolicy(path, policy string) error {
	if policy == "" {
		return nil
	}
	var allowed []string
	switch path {
	case "layout/set", "layout/import":
		allowed = []string{"error", "swap"}
	case "layout/restore":
		allowed = []string{"error", "swap", "displace"}
	case "group/copy":
		allowed = []string{"auto", "error"}
	case "item/move", "container/move":
		allowed = []string{"error", "swap", "auto"}
	default:
		allowed = []string{"error", "auto"}
	}
	if !slices.Contains(allowed, policy) {
		return fmt.Errorf("%s 的 --on-conflict 只接受 %s", path, strings.Join(allowed, "、"))
	}
	return nil
}

func validateLayoutOperationRules(path string, a Args) error {
	switch path {
	case "layout/set":
		if a["items"] != "" {
			if a["id"] != "" || a["x"] != "" || a["y"] != "" || a["kind"] != "" {
				return fmt.Errorf("不能同时指定 --items 与 --id/--x/--y/--kind")
			}
			return nil
		}
		if a["id"] == "" || a["x"] == "" || a["y"] == "" {
			return fmt.Errorf("请指定 --id、--x、--y 进行单个定位，或指定 --items 进行批量定位")
		}
	case "layout/get":
		if a["x"] != "" {
			if a["id"] != "" {
				return fmt.Errorf("不能同时指定 --id 和 --x/--y")
			}
			if a["category"] == "" || (a["group"] == "" && a["container"] == "") {
				return fmt.Errorf("按坐标查询请指定 --category 以及 --group 或 --container")
			}
		}
	case "layout/swap":
		if strings.TrimSpace(a["a"]) == strings.TrimSpace(a["b"]) && a["kind-a"] == a["kind-b"] {
			return fmt.Errorf("不能与自身交换位置")
		}
	}
	return nil
}
