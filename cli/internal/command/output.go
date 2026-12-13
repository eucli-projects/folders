package command

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	control "fast-window-folders-control"
)

func render(w io.Writer, r control.Reply, machine bool, outputPath string) error {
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
		writeSuccess(&b, r, outputPath)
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

func writeSuccess(b *strings.Builder, r control.Reply, outputPath string) {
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
		writeMapData(b, v, outputPath)
	}
	if r.Version != "" {
		fmt.Fprintf(b, "\n版本 %s", r.Version)
	}
}

func writeMapData(b *strings.Builder, row map[string]any, outputPath string) {
	if container, ok := row["container"].(map[string]any); ok {
		writeContainerDetail(b, container, row["items"])
		return
	}
	if group, ok := row["group"].(map[string]any); ok && row["itemsAdded"] != nil {
		writeCopyGroupSummary(b, group, row)
		return
	}
	if _, hasOccupied := row["occupied"]; hasOccupied {
		writeLayoutCoordLookup(b, row)
		return
	}
	if row["format"] == "folders-layout" {
		writeLayoutSnapshotSummary(b, row, outputPath)
		return
	}
	if _, hasPositioned := row["positioned"]; hasPositioned {
		writeLayoutList(b, row)
		return
	}
	if row["status"] == "saved" {
		writeSavedSummary(b, row)
		return
	}
	if row["kind"] != nil && row["pageOrder"] != nil && row["target"] == nil {
		b.WriteByte('\n')
		b.WriteString(formatLayoutEntryRow(row))
		return
	}
	b.WriteByte('\n')
	b.WriteString(formatRow(row))
}

func writeSavedSummary(b *strings.Builder, row map[string]any) {
	parts := []string{}
	if count, ok := row["count"]; ok {
		parts = append(parts, fmt.Sprintf("共处理 %v 条", count))
	}
	if swapped, ok := positiveInt(row["swapped"]); ok {
		parts = append(parts, fmt.Sprintf("交换 %d", swapped))
	}
	if displaced, ok := positiveInt(row["displaced"]); ok {
		parts = append(parts, fmt.Sprintf("让位 %d", displaced))
	}
	if skipped, ok := positiveInt(row["skipped"]); ok {
		parts = append(parts, fmt.Sprintf("跳过 %d", skipped))
	}
	if len(parts) > 0 {
		b.WriteByte('\n')
		b.WriteString(strings.Join(parts, "  "))
	}
	if items, ok := row["items"].([]any); ok {
		for _, item := range items {
			b.WriteByte('\n')
			b.WriteString(formatRow(item))
		}
	}
	if entries, ok := row["entries"].([]any); ok {
		for _, entry := range entries {
			if m, ok := entry.(map[string]any); ok {
				b.WriteByte('\n')
				b.WriteString(formatLayoutEntryRow(m))
			}
		}
	}
}

func writeLayoutCoordLookup(b *strings.Builder, row map[string]any) {
	b.WriteByte('\n')
	loc := fmt.Sprintf("坐标 (%v, %v)", row["x"], row["y"])
	if gl := formatNamedID(textField(row, "groupName"), textField(row, "groupId")); gl != "" {
		loc += "  组:" + gl
	}
	if cl := formatNamedID(textField(row, "containerName"), textField(row, "containerId")); cl != "" {
		loc += "  夹:" + cl
	}
	if occupied, _ := row["occupied"].(bool); !occupied {
		b.WriteString(loc + "  状态:空位")
		return
	}
	b.WriteString(loc + "  状态:已占用")
	if entry, ok := row["entry"].(map[string]any); ok {
		b.WriteByte('\n')
		b.WriteString(formatLayoutEntryRow(entry))
	}
}

func writeLayoutList(b *strings.Builder, row map[string]any) {
	entries, _ := row["entries"].([]any)
	fmt.Fprintf(b, "  (%d 条，已定位 %v / 自动 %v)", len(entries), row["positioned"], row["unpositioned"])
	for _, entry := range entries {
		if m, ok := entry.(map[string]any); ok {
			b.WriteByte('\n')
			b.WriteString(formatLayoutEntryRow(m))
		}
	}
}

func writeLayoutSnapshotSummary(b *strings.Builder, row map[string]any, outputPath string) {
	entries, _ := row["entries"].([]any)
	fmt.Fprintf(b, "  (%d 条快照)", len(entries))
	if outputPath != "" {
		fmt.Fprintf(b, "\n已写入：%s", outputPath)
		return
	}
	for _, entry := range entries {
		if m, ok := entry.(map[string]any); ok {
			b.WriteByte('\n')
			b.WriteString(formatLayoutEntryRow(m))
		}
	}
}

func formatLayoutEntryRow(row map[string]any) string {
	kindLabel := "收藏"
	if textField(row, "kind") == "container" {
		kindLabel = "收纳夹"
	}
	fields := []string{kindLabel, fmt.Sprint(row["id"]), fmt.Sprint(row["name"])}
	if cat := textField(row, "categoryId"); cat != "" {
		fields = append(fields, "分类:"+cat)
	}
	if gl := formatNamedID(textField(row, "groupName"), textField(row, "groupId")); gl != "" {
		fields = append(fields, "组:"+gl)
	}
	if cl := formatNamedID(textField(row, "containerName"), textField(row, "containerId")); cl != "" {
		fields = append(fields, "夹:"+cl)
	}
	if coord := formatCoordField(row["layout"]); coord != "" {
		fields = append(fields, "坐标:"+coord)
	} else {
		fields = append(fields, "坐标:自动")
	}
	return strings.Join(fields, "\t")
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
	if coord := formatCoordField(container["layout"]); coord != "" {
		fmt.Fprintf(b, "  坐标:%s", coord)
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
	containerID := textField(row, "containerId")
	if cl := formatNamedID(textField(row, "containerName"), containerID); cl != "" {
		fields = append(fields, "夹:"+cl)
	}
	layoutVal := row["layout"]
	if containerID != "" {
		layoutVal = row["containerLayout"]
	}
	if coord := formatCoordField(layoutVal); coord != "" {
		fields = append(fields, "坐标:"+coord)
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
	if coord := formatCoordField(row["layout"]); coord != "" {
		fields = append(fields, "坐标:"+coord)
	}
	fields = append(fields, fmt.Sprintf("成员:%v", row["itemCount"]))
	return strings.Join(fields, "\t")
}

func formatCoordField(value any) string {
	m, ok := value.(map[string]any)
	if !ok || m["x"] == nil || m["y"] == nil {
		return ""
	}
	return fmt.Sprintf("(%v,%v)", m["x"], m["y"])
}

func positiveInt(value any) (int, bool) {
	switch v := value.(type) {
	case float64:
		return int(v), int(v) > 0
	case int:
		return v, v > 0
	default:
		return 0, false
	}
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
