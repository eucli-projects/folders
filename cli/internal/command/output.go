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
		fmt.Fprintf(&b, "%s %s %s：%s", r.Operation, r.Category, r.ID, r.Error)
	} else if s, ok := r.Data.(string); ok {
		b.WriteString(s)
	} else {
		fmt.Fprintf(&b, "%s 成功", strings.ReplaceAll(r.Operation, "/", " "))
		if r.Category != "" {
			fmt.Fprintf(&b, "  分类 %s", r.Category)
		}
		if r.ID != "" {
			fmt.Fprintf(&b, "  ID %s", r.ID)
		}
		switch v := r.Data.(type) {
		case []any:
			fmt.Fprintf(&b, "  (%d 条)", len(v))
			for _, row := range v {
				b.WriteByte('\n')
				b.WriteString(formatRow(row))
			}
		case map[string]any:
			if v["status"] != "saved" {
				b.WriteByte('\n')
				b.WriteString(formatRow(v))
			}
		}
		if r.Version != "" {
			fmt.Fprintf(&b, "\n版本 %s", r.Version)
		}
	}
	_, err := fmt.Fprintln(w, b.String())
	return err
}

func formatRow(value any) string {
	row, ok := value.(map[string]any)
	if !ok {
		return fmt.Sprint(value)
	}
	if row["name"] != nil {
		fields := []string{fmt.Sprint(row["id"]), fmt.Sprint(row["name"])}
		if group := row["groupId"]; group != nil {
			fields = append(fields, "组:"+fmt.Sprint(group))
		}
		if target, ok := row["target"].(map[string]any); ok {
			path := target["path"]
			if path == nil {
				path = target["url"]
			}
			fields = append(fields, fmt.Sprint(target["kind"]), fmt.Sprint(path))
		}
		return strings.Join(fields, "\t")
	}
	raw, _ := json.Marshal(row)
	return string(raw)
}
