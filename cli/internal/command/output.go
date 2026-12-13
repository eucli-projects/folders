package command

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	control "fast-window-folders-control"
)

func render(w io.Writer, r control.Reply, machine bool) error {
	if machine {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		return enc.Encode(r)
	}
	var b strings.Builder
	if !r.OK {
		writeFailure(&b, r)
	} else if s, ok := r.Data.(string); ok {
		b.WriteString(s)
	} else {
		writeSuccess(&b, r)
	}
	_, err := fmt.Fprintln(w, b.String())
	return err
}

func writeFailure(b *strings.Builder, r control.Reply) {
	parts := make([]string, 0, 3)
	for _, p := range []string{r.Operation, r.Category, r.ID} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 0 {
		fmt.Fprintf(b, "%s：%s", strings.Join(parts, " "), r.Error)
		return
	}
	b.WriteString(r.Error)
}

func writeSuccess(b *strings.Builder, r control.Reply) {
	fmt.Fprintf(b, "%s 成功", strings.ReplaceAll(r.Operation, "/", " "))
	if r.Category != "" {
		fmt.Fprintf(b, "  分类 %s", r.Category)
	}
	if r.ID != "" {
		fmt.Fprintf(b, "  ID %s", r.ID)
	}
	switch v := r.Data.(type) {
	case []any:
		fmt.Fprintf(b, "  (%d 条)", len(v))
		for _, row := range v {
			b.WriteByte('\n')
			b.WriteString(formatRow(row))
		}
	case map[string]any:
		writeMapData(b, v)
	}
	if r.Version != "" {
		fmt.Fprintf(b, "\n版本 %s", r.Version)
	}
}

func writeMapData(b *strings.Builder, row map[string]any) {
	if container, ok := row["container"].(map[string]any); ok {
		writeContainerDetail(b, container, row["items"])
		return
	}
	if group, ok := row["group"].(map[string]any); ok && row["itemsAdded"] != nil {
		writeCopyGroupSummary(b, group, row)
		return
	}
	if row["status"] == "saved" {
		if count, ok := row["count"]; ok {
			fmt.Fprintf(b, "\n共处理 %v 条", count)
		}
		if items, ok := row["items"].([]any); ok {
			for _, item := range items {
				b.WriteByte('\n')
				b.WriteString(formatRow(item))
			}
		}
		return
	}
	b.WriteByte('\n')
	b.WriteString(formatRow(row))
}

func writeContainerDetail(b *strings.Builder, container map[string]any, rawItems any) {
	items, _ := rawItems.([]any)
	b.WriteByte('\n')
	b.WriteString("收纳夹：")
	b.WriteString(fmt.Sprint(container["name"]))
	fmt.Fprintf(b, " (%v)", container["id"])
	if cat := textField(container, "categoryId"); cat != "" {
		fmt.Fprintf(b, "  分类:%s", cat)
	}
	if gl := formatNamedID(textField(container, "groupName"), textField(container, "groupId")); gl != "" {
		fmt.Fprintf(b, "  组:%s", gl)
	}
	fmt.Fprintf(b, "  成员:%d", len(items))
	for _, item := range items {
		b.WriteString("\n  ")
		b.WriteString(formatRow(item))
	}
}

func writeCopyGroupSummary(b *strings.Builder, group, row map[string]any) {
	state := "复用已有"
	if created, _ := row["createdGroup"].(bool); created {
		state = "新建"
	}
	fmt.Fprintf(b, "\n目标分组：%v (%v) [%s]  收纳夹：新建 %v / 复用 %v  收藏引用：新增 %v / 跳过 %v",
		group["name"], group["id"], state,
		row["containersCreated"], row["containersReused"],
		row["itemsAdded"], row["itemsSkipped"])
}

func formatRow(value any) string {
	row, ok := value.(map[string]any)
	if !ok {
		return fmt.Sprint(value)
	}
	if row["name"] == nil {
		raw, _ := json.Marshal(row)
		return string(raw)
	}
	if target, ok := row["target"].(map[string]any); ok {
		return formatItemRow(row, target)
	}
	if _, hasCount := row["itemCount"]; hasCount {
		return formatContainerRow(row)
	}
	fields := []string{fmt.Sprint(row["id"]), fmt.Sprint(row["name"])}
	if gl := formatNamedID(textField(row, "groupName"), textField(row, "groupId")); gl != "" {
		fields = append(fields, "组:"+gl)
	}
	return strings.Join(fields, "\t")
}

func formatItemRow(row, target map[string]any) string {
	fields := []string{fmt.Sprint(row["id"]), fmt.Sprint(row["name"])}
	if gl := formatNamedID(textField(row, "groupName"), textField(row, "groupId")); gl != "" {
		fields = append(fields, "组:"+gl)
	}
	if cl := formatNamedID(textField(row, "containerName"), textField(row, "containerId")); cl != "" {
		fields = append(fields, "夹:"+cl)
	}
	if srcID := textField(row, "sourceItemId"); srcID != "" {
		fields = append(fields, "来源:"+textField(row, "sourceCategoryId")+"/"+srcID)
	}
	dest := target["path"]
	if dest == nil || fmt.Sprint(dest) == "" {
		dest = target["url"]
	}
	fields = append(fields, fmt.Sprint(target["kind"]), fmt.Sprint(dest))
	return strings.Join(fields, "\t")
}

func formatContainerRow(row map[string]any) string {
	fields := []string{fmt.Sprint(row["id"]), fmt.Sprint(row["name"])}
	if cat := textField(row, "categoryId"); cat != "" {
		fields = append(fields, "分类:"+cat)
	}
	if gl := formatNamedID(textField(row, "groupName"), textField(row, "groupId")); gl != "" {
		fields = append(fields, "组:"+gl)
	}
	fields = append(fields, fmt.Sprintf("成员:%v", row["itemCount"]))
	return strings.Join(fields, "\t")
}

func formatNamedID(name, id string) string {
	if name != "" && id != "" && name != id {
		return name + "(" + id + ")"
	}
	if name != "" {
		return name
	}
	return id
}

func textField(row map[string]any, key string) string {
	v, ok := row[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}
