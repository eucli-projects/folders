package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	control "fast-window-folders-control"
)

func (svc *service) externalHandler(server *http.Server) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !svc.external.allows(server, r) {
			writeJSONResponse(w, 401, control.Reply{Error: "访问 Key 无效或缺失，请检查 CLI 连接配置"})
			return
		}
		path, ok := strings.CutPrefix(r.URL.Path, control.BasePath)
		op, exists := control.Lookup(path)
		if !ok || !exists {
			writeJSONResponse(w, 404, control.Reply{Error: "未提供该操作"})
			return
		}
		method := "GET"
		if op.Mode != control.Read {
			method = "POST"
		}
		if r.Method != method {
			w.Header().Set("Allow", method)
			writeJSONResponse(w, 405, control.Reply{Operation: path, Error: "请求方法应为 " + method})
			return
		}
		args, err := readControlArgs(w, r)
		if err == nil {
			err = op.Validate(args)
		}
		if err != nil {
			writeJSONResponse(w, 400, control.Reply{Operation: path, ID: args["id"], Category: args["category"], Error: err.Error()})
			return
		}
		reply, status := svc.performExternal(r, op, args)
		writeJSONResponse(w, status, reply)
	})
}

func writeJSONResponse(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func readControlArgs(w http.ResponseWriter, r *http.Request) (control.Args, error) {
	args := control.Args{}
	if r.Method == "GET" {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			return nil, err
		}
		for k, vs := range q {
			if len(vs) != 1 {
				return nil, fmt.Errorf("参数 %s 重复", k)
			}
			args[k] = vs[0]
		}
		return args, nil
	}
	if r.URL.RawQuery != "" {
		return nil, errors.New("写操作请仅使用 JSON 请求体")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 JSON: %w", err)
	}
	if err := json.Unmarshal(body, &args); err != nil || args == nil {
		return nil, errors.New("需要字符串字段组成的 JSON 对象")
	}
	return args, nil
}

// The version is computed from managed content, not selection changes or wall-clock timestamps.
func collectionVersion(doc collectionsDoc) (string, error) {
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	for _, part := range []any{doc.CategoryOrder, doc.Categories, doc.AllView} {
		if err := encoder.Encode(part); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// Compare and mutate under the same lock used by the desktop and Fast Window capability calls.
func (svc *service) performExternal(r *http.Request, op control.Operation, a control.Args) (control.Reply, int) {
	reply := control.Reply{Operation: op.Path, ID: a["id"], Category: a["category"]}
	if strings.HasPrefix(op.Path, "all-view/") {
		reply.Category = "all"
	}
	if op.Path == "health" {
		reply.OK = true
		reply.Data = map[string]any{"service": "folders", "apiVersion": 1}
		return reply, 200
	}
	fail := func(code int, err error) (control.Reply, int) {
		reply.Error = localizeExternalError(err)
		return reply, code
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if err := r.Context().Err(); err != nil {
		return fail(408, err)
	}
	doc, err := svc.readCollections()
	if err != nil {
		return fail(500, err)
	}
	reply.Version, err = collectionVersion(doc)
	if err != nil {
		return fail(500, err)
	}
	if op.Mode == control.Read {
		reply.Data, err = externalQuery(doc, op.Path, reply.Version, a)
		if err != nil {
			return fail(400, err)
		}
		populateQueryReplyMeta(&reply)
		reply.OK = true
		return reply, http.StatusOK
	}
	if op.Mode == control.Change && !matchesExpectedVersion(a["expected-version"], reply.Version) {
		return fail(409, errors.New("收藏数据已变更，请重新查询后核对版本"))
	}
	result, err := svc.externalMutation(doc, op.Path, a)
	if err != nil {
		return fail(400, err)
	}
	svc.changes.publish()
	if result.ID != "" {
		reply.ID = result.ID
	}
	reply.Data = result.Data
	next, err := svc.readCollections()
	if err != nil {
		return fail(500, fmt.Errorf("操作已写入，复核失败: %w", err))
	}
	reply.Version, err = collectionVersion(next)
	if err != nil {
		return fail(500, err)
	}
	reply.OK = true
	return reply, http.StatusOK
}

func matchesExpectedVersion(expected, actual string) bool {
	expected = strings.TrimSpace(expected)
	if expected == actual {
		return true
	}
	return len(expected) >= 8 && strings.HasPrefix(actual, expected)
}

func populateQueryReplyMeta(reply *control.Reply) {
	switch v := reply.Data.(type) {
	case externalItemView:
		if reply.Category == "" {
			reply.Category = v.CategoryID
		}
		reply.ID = v.ID
	case layoutEntryView:
		if reply.Category == "" {
			reply.Category = v.CategoryID
		}
		reply.ID = v.ID
	case collectionGroup:
		reply.ID = v.ID
	case map[string]any:
		if c, ok := v["container"].(externalContainerView); ok {
			if reply.Category == "" {
				reply.Category = c.CategoryID
			}
			reply.ID = c.ID
		}
	}
}
