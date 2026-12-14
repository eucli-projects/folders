package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
)

const (
	textSelectionProtocolID      = "text-selection.actions"
	textSelectionProtocolVersion = "1.0.0"
	textSelectionServiceKey      = textSelectionProtocolID + "@" + textSelectionProtocolVersion
	textSelectionBasePath        = "/fw-services/" + textSelectionProtocolID + "/" + textSelectionProtocolVersion
	textSelectionActionAdd       = "add-collection"
	maxServiceRequestBodyBytes   = 1 << 20
)

type textSelectionConnectionInfo struct {
	Transport string                  `json:"transport"`
	BaseURL   string                  `json:"baseUrl"`
	Auth      textSelectionAuthConfig `json:"auth"`
}

type textSelectionAuthConfig struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

type textSelectionOptionItem struct {
	Value       any    `json:"value"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
}

type textSelectionValueSource struct {
	Kind               string                    `json:"kind"`
	Options            []textSelectionOptionItem `json:"options,omitempty"`
	DependsOn          []string                  `json:"dependsOn,omitempty"`
	SupportsSearch     bool                      `json:"supportsSearch,omitempty"`
	SupportsPagination bool                      `json:"supportsPagination,omitempty"`
}

type textSelectionParameterDescriptor struct {
	Name        string                    `json:"name"`
	Label       string                    `json:"label"`
	Description string                    `json:"description,omitempty"`
	Type        string                    `json:"type"`
	Semantic    string                    `json:"semantic,omitempty"`
	Required    bool                      `json:"required"`
	ValueSource *textSelectionValueSource `json:"valueSource,omitempty"`
}

type textSelectionOutputDescriptor struct {
	HasData      bool           `json:"hasData"`
	TextOptional bool           `json:"textOptional"`
	Description  string         `json:"description,omitempty"`
	Schema       map[string]any `json:"schema,omitempty"`
}

type textSelectionActionDescriptor struct {
	ID             string                             `json:"id"`
	Name           string                             `json:"name"`
	Description    string                             `json:"description,omitempty"`
	SelectionParam string                             `json:"selectionParam"`
	Parameters     []textSelectionParameterDescriptor `json:"parameters"`
	Output         *textSelectionOutputDescriptor     `json:"output,omitempty"`
}

type textSelectionActionsResponse struct {
	Protocol string                          `json:"protocol"`
	Version  string                          `json:"version"`
	Actions  []textSelectionActionDescriptor `json:"actions"`
}

type textSelectionOptionsRequest struct {
	ActionID  string         `json:"actionId"`
	Parameter string         `json:"parameter"`
	Arguments map[string]any `json:"arguments"`
	Search    string         `json:"search,omitempty"`
	Cursor    *string        `json:"cursor,omitempty"`
	Limit     *int           `json:"limit,omitempty"`
}

type textSelectionOptionsResponse struct {
	Options    []textSelectionOptionItem `json:"options"`
	NextCursor *string                   `json:"nextCursor"`
	HasMore    bool                      `json:"hasMore"`
}

type textSelectionExecuteRequest struct {
	ActionID  string         `json:"actionId"`
	Arguments map[string]any `json:"arguments"`
	RequestID string         `json:"requestId,omitempty"`
	TimeoutMS *int64         `json:"timeoutMs,omitempty"`
}

type textSelectionExecuteResponse struct {
	Status string `json:"status"`
	Text   string `json:"text,omitempty"`
	Data   any    `json:"data,omitempty"`
}

type textSelectionErrorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
	Details any               `json:"details,omitempty"`
}

type textSelectionError struct {
	status int
	body   textSelectionErrorBody
}

func (e *textSelectionError) Error() string {
	return fmt.Sprintf("%s: %s", e.body.Code, e.body.Message)
}

func newTextSelectionError(status int, code, message string, fields map[string]string) *textSelectionError {
	return &textSelectionError{
		status: status,
		body: textSelectionErrorBody{
			Code:    code,
			Message: message,
			Fields:  fields,
		},
	}
}

type textSelectionServer struct {
	svc   *service
	token string
}

type runningTextSelectionService struct {
	connection textSelectionConnectionInfo
	server     *http.Server
	listener   net.Listener
}

func (r *runningTextSelectionService) close() {
	if r == nil {
		return
	}
	if r.server != nil {
		_ = r.server.Close()
	}
	if r.listener != nil {
		_ = r.listener.Close()
	}
}

func startTextSelectionService(svc *service) (*runningTextSelectionService, error) {
	token, err := generateServiceSessionToken("folders-tsa")
	if err != nil {
		return nil, fmt.Errorf("failed to generate text-selection service token: %w", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("failed to bind text-selection service listener: %w", err)
	}
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		return nil, errors.New("unexpected listener address type")
	}

	httpServer := &http.Server{Handler: newTextSelectionHTTPHandler(svc, token)}
	running := &runningTextSelectionService{
		connection: textSelectionConnectionInfo{
			Transport: "http",
			BaseURL:   fmt.Sprintf("http://127.0.0.1:%d%s", addr.Port, textSelectionBasePath),
			Auth: textSelectionAuthConfig{
				Type:  "bearer",
				Token: token,
			},
		},
		server:   httpServer,
		listener: listener,
	}

	go func() {
		_ = httpServer.Serve(listener)
	}()

	return running, nil
}

func generateServiceSessionToken(prefix string) (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return prefix + "-" + hex.EncodeToString(raw[:]), nil
}

func newTextSelectionHTTPHandler(svc *service, token string) http.Handler {
	server := &textSelectionServer{svc: svc, token: token}
	return http.HandlerFunc(server.serveHTTP)
}

func (s *textSelectionServer) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r) {
		return
	}

	switch r.URL.Path {
	case textSelectionBasePath + "/actions":
		s.handleListActions(w, r)
	case textSelectionBasePath + "/options":
		s.handleQueryOptions(w, r)
	case textSelectionBasePath + "/execute":
		s.handleExecute(w, r)
	default:
		writeServiceError(w, newTextSelectionError(http.StatusNotFound, "INVALID_REQUEST", "服务端点不存在", nil))
	}
}

func (s *textSelectionServer) authorize(w http.ResponseWriter, r *http.Request) bool {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	prefix, provided, ok := strings.Cut(auth, " ")
	if !ok || !strings.EqualFold(prefix, "Bearer") {
		writeServiceError(w, newTextSelectionError(http.StatusUnauthorized, "UNAUTHORIZED", "缺少有效的 Bearer 业务访问令牌", nil))
		return false
	}
	provided = strings.TrimSpace(provided)
	if len(provided) != len(s.token) || subtle.ConstantTimeCompare([]byte(provided), []byte(s.token)) != 1 {
		writeServiceError(w, newTextSelectionError(http.StatusUnauthorized, "UNAUTHORIZED", "业务访问令牌无效", nil))
		return false
	}
	return true
}

func (s *textSelectionServer) handleListActions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeServiceError(w, newTextSelectionError(http.StatusMethodNotAllowed, "INVALID_REQUEST", "仅支持 GET 查询动作清单", nil))
		return
	}
	writeServiceJSON(w, http.StatusOK, textSelectionActionsManifest())
}

func (s *textSelectionServer) handleQueryOptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeServiceError(w, newTextSelectionError(http.StatusMethodNotAllowed, "INVALID_REQUEST", "仅支持 POST 查询动态选项", nil))
		return
	}
	var req textSelectionOptionsRequest
	if err := decodeServiceJSONBody(r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	resp, err := queryTextSelectionOptions(s.svc, req)
	if err != nil {
		writeServiceError(w, asTextSelectionError(err))
		return
	}
	writeServiceJSON(w, http.StatusOK, resp)
}

func (s *textSelectionServer) handleExecute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeServiceError(w, newTextSelectionError(http.StatusMethodNotAllowed, "INVALID_REQUEST", "仅支持 POST 执行动作", nil))
		return
	}
	var req textSelectionExecuteRequest
	if err := decodeServiceJSONBody(r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	if strings.TrimSpace(req.ActionID) != textSelectionActionAdd {
		writeServiceError(w, newTextSelectionError(
			http.StatusNotFound,
			"ACTION_NOT_FOUND",
			fmt.Sprintf("未知划词动作: %s", strings.TrimSpace(req.ActionID)),
			nil,
		))
		return
	}
	resp, err := executeTextSelectionAddCollection(r.Context(), s.svc, req.Arguments)
	if err != nil {
		writeServiceError(w, asTextSelectionError(err))
		return
	}
	writeServiceJSON(w, http.StatusOK, resp)
}

func textSelectionActionsManifest() textSelectionActionsResponse {
	return textSelectionActionsResponse{
		Protocol: textSelectionProtocolID,
		Version:  textSelectionProtocolVersion,
		Actions: []textSelectionActionDescriptor{
			{
				ID:             textSelectionActionAdd,
				Name:           "添加收藏",
				Description:    "将选中文本作为网址、文件夹路径或文件路径添加到收藏集指定片区和分组。",
				SelectionParam: "target",
				Parameters: []textSelectionParameterDescriptor{
					{
						Name:        "target",
						Label:       "收藏目标",
						Description: "网址（http/https）或本地文件夹/文件路径",
						Type:        "string",
						Semantic:    "text",
						Required:    true,
						ValueSource: &textSelectionValueSource{Kind: "free"},
					},
					{
						Name:        "categoryId",
						Label:       "片区",
						Description: "目标收藏片区（文件夹、网址或文件）",
						Type:        "string",
						Required:    true,
						ValueSource: &textSelectionValueSource{
							Kind: "static",
							Options: []textSelectionOptionItem{
								{Value: "folder", Label: "文件夹"},
								{Value: "url", Label: "网址"},
								{Value: "file", Label: "文件"},
							},
						},
					},
					{
						Name:        "groupId",
						Label:       "分组",
						Description: "目标片区下的分组，须先确定片区后再查询",
						Type:        "string",
						Required:    true,
						ValueSource: &textSelectionValueSource{
							Kind:               "dynamic",
							DependsOn:          []string{"categoryId"},
							SupportsSearch:     true,
							SupportsPagination: true,
						},
					},
				},
				Output: &textSelectionOutputDescriptor{
					HasData:      true,
					TextOptional: true,
					Description:  "返回新建收藏条目的标识、名称、目标信息及所属片区和分组",
					Schema: map[string]any{
						"type":                 "object",
						"required":             []string{"itemId", "name", "categoryId", "groupId", "target"},
						"additionalProperties": false,
						"properties": map[string]any{
							"itemId":     map[string]any{"type": "string", "description": "新建收藏条目 ID"},
							"name":       map[string]any{"type": "string", "description": "条目显示名称"},
							"categoryId": map[string]any{"type": "string", "enum": []string{"folder", "url", "file"}, "description": "所属片区 ID"},
							"groupId":    map[string]any{"type": "string", "description": "所属分组 ID"},
							"target": map[string]any{
								"type":                 "object",
								"required":             []string{"kind"},
								"additionalProperties": false,
								"properties": map[string]any{
									"kind": map[string]any{"type": "string", "enum": []string{"folder", "url", "file"}},
									"path": map[string]any{"type": "string"},
									"url":  map[string]any{"type": "string"},
								},
							},
						},
					},
				},
			},
		},
	}
}

func queryTextSelectionOptions(svc *service, req textSelectionOptionsRequest) (textSelectionOptionsResponse, error) {
	actionID := strings.TrimSpace(req.ActionID)
	if actionID != textSelectionActionAdd {
		return textSelectionOptionsResponse{}, newTextSelectionError(
			http.StatusNotFound,
			"ACTION_NOT_FOUND",
			fmt.Sprintf("未知划词动作: %s", actionID),
			nil,
		)
	}

	param := strings.TrimSpace(req.Parameter)
	switch param {
	case "groupId":
		return queryGroupOptionsForCategory(svc, req)
	case "categoryId", "target":
		return textSelectionOptionsResponse{}, newTextSelectionError(
			http.StatusBadRequest,
			"OPTIONS_NOT_DYNAMIC",
			fmt.Sprintf("参数 %s 不支持动态选项查询", param),
			map[string]string{param: "该参数不是动态选项"},
		)
	default:
		return textSelectionOptionsResponse{}, newTextSelectionError(
			http.StatusNotFound,
			"PARAMETER_NOT_FOUND",
			fmt.Sprintf("未知动作参数: %s", param),
			nil,
		)
	}
}

const maxOptionsPageLimit = 200

func queryGroupOptionsForCategory(svc *service, req textSelectionOptionsRequest) (textSelectionOptionsResponse, error) {
	categoryID, err := resolveDependencyCategoryID(req.Arguments)
	if err != nil {
		return textSelectionOptionsResponse{}, err
	}
	offset, limit, err := parseOptionsPagination(req.Cursor, req.Limit)
	if err != nil {
		return textSelectionOptionsResponse{}, err
	}

	svc.mu.Lock()
	defer svc.mu.Unlock()
	if err := svc.ensureReady(); err != nil {
		return textSelectionOptionsResponse{}, newTextSelectionError(http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
	}
	doc, err := svc.readCollections()
	if err != nil {
		return textSelectionOptionsResponse{}, newTextSelectionError(http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
	}
	workspace, _, err := workspaceByID(doc, categoryID)
	if err != nil {
		return textSelectionOptionsResponse{}, newTextSelectionError(http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
	}

	filtered := filterWorkspaceGroups(workspace.Groups, req.Search)
	return sliceOptionPage(filtered, offset, limit), nil
}

func parseOptionsPagination(cursor *string, limit *int) (int, int, error) {
	offset := 0
	if cursor != nil {
		trimmed := strings.TrimSpace(*cursor)
		if trimmed != "" {
			rawOffset, ok := strings.CutPrefix(trimmed, "offset:")
			if !ok {
				return 0, 0, newTextSelectionError(http.StatusBadRequest, "INVALID_ARGUMENT", "cursor 格式不合法", map[string]string{"cursor": "无效的分页游标"})
			}
			parsed, err := strconv.Atoi(rawOffset)
			if err != nil || parsed < 0 {
				return 0, 0, newTextSelectionError(http.StatusBadRequest, "INVALID_ARGUMENT", "cursor 偏移量不合法", map[string]string{"cursor": "无效的分页游标"})
			}
			offset = parsed
		}
	}
	pageSize := 0
	if limit != nil {
		if *limit <= 0 || *limit > maxOptionsPageLimit {
			return 0, 0, newTextSelectionError(http.StatusBadRequest, "INVALID_ARGUMENT", fmt.Sprintf("limit 必须为 1 到 %d 之间的整数", maxOptionsPageLimit), map[string]string{"limit": "分页大小不合法"})
		}
		pageSize = *limit
	}
	return offset, pageSize, nil
}

func filterWorkspaceGroups(groups []collectionGroup, rawSearch string) []textSelectionOptionItem {
	needle := strings.ToLower(strings.TrimSpace(rawSearch))
	options := make([]textSelectionOptionItem, 0, len(groups))
	for _, group := range groups {
		if needle != "" {
			matchesName := strings.Contains(strings.ToLower(group.Name), needle)
			matchesID := strings.Contains(strings.ToLower(group.ID), needle)
			if !matchesName && !matchesID {
				continue
			}
		}
		options = append(options, textSelectionOptionItem{
			Value: group.ID,
			Label: group.Name,
		})
	}
	return options
}

func sliceOptionPage(all []textSelectionOptionItem, offset, limit int) textSelectionOptionsResponse {
	if offset >= len(all) {
		return textSelectionOptionsResponse{
			Options:    []textSelectionOptionItem{},
			NextCursor: nil,
			HasMore:    false,
		}
	}
	end := len(all)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	var nextCursor *string
	hasMore := end < len(all)
	if hasMore {
		cursorText := fmt.Sprintf("offset:%d", end)
		nextCursor = &cursorText
	}
	return textSelectionOptionsResponse{
		Options:    all[offset:end],
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}
}

func resolveDependencyCategoryID(args map[string]any) (string, error) {
	raw, exists := args["categoryId"]
	if !exists || raw == nil {
		return "", newTextSelectionError(
			http.StatusBadRequest,
			"MISSING_DEPENDENCY",
			"请先确定片区后再查询分组",
			map[string]string{"categoryId": "片区未确定，不能查询分组"},
		)
	}
	text, ok := raw.(string)
	if !ok {
		return "", newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			"categoryId 必须是字符串",
			map[string]string{"categoryId": "必须是字符串"},
		)
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", newTextSelectionError(
			http.StatusBadRequest,
			"MISSING_DEPENDENCY",
			"请先确定片区后再查询分组",
			map[string]string{"categoryId": "片区不能为空"},
		)
	}
	categoryID := normalizeCategoryID(trimmed)
	if categoryID == "" {
		return "", newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			"categoryId 必须是 folder、url 或 file",
			map[string]string{"categoryId": "必须是 folder、url 或 file"},
		)
	}
	return categoryID, nil
}

func executeTextSelectionAddCollection(
	ctx context.Context,
	svc *service,
	args map[string]any,
) (textSelectionExecuteResponse, error) {
	if err := ctx.Err(); err != nil {
		return textSelectionExecuteResponse{}, newTextSelectionError(http.StatusBadRequest, "CANCELLED", "动作执行已取消", nil)
	}

	parsed, err := parseAddCollectionArguments(args)
	if err != nil {
		return textSelectionExecuteResponse{}, err
	}

	svc.mu.Lock()
	defer svc.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return textSelectionExecuteResponse{}, newTextSelectionError(http.StatusBadRequest, "CANCELLED", "动作执行已取消", nil)
	}
	if err := svc.ensureReady(); err != nil {
		return textSelectionExecuteResponse{}, newTextSelectionError(http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
	}
	if err := verifyCategoryGroupExists(svc, parsed.categoryID, parsed.groupID); err != nil {
		return textSelectionExecuteResponse{}, err
	}

	view, err := svc.addItemInput(parsed.categoryID, collectionItemInput{
		Target:  parsed.target,
		GroupID: parsed.groupID,
	})
	if err != nil {
		return textSelectionExecuteResponse{}, newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			err.Error(),
			map[string]string{"target": err.Error()},
		)
	}
	svc.changes.publish()

	created := view.Items[len(view.Items)-1]
	return textSelectionExecuteResponse{
		Status: "completed",
		Text:   formatAddCollectionSuccessText(parsed.categoryID, created.GroupID, view.Groups),
		Data: map[string]any{
			"itemId":     created.ID,
			"name":       created.Name,
			"categoryId": parsed.categoryID,
			"groupId":    created.GroupID,
			"target":     created.Target,
		},
	}, nil
}

type parsedAddCollectionArgs struct {
	categoryID string
	groupID    string
	target     collectionTarget
}

func parseAddCollectionArguments(args map[string]any) (parsedAddCollectionArgs, error) {
	if args == nil {
		return parsedAddCollectionArgs{}, newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			"缺少 arguments 参数对象",
			map[string]string{"target": "收藏目标不能为空"},
		)
	}

	targetText, err := requiredStringArgument(args, "target", "收藏目标不能为空")
	if err != nil {
		return parsedAddCollectionArgs{}, err
	}
	categoryRaw, err := requiredStringArgument(args, "categoryId", "片区不能为空")
	if err != nil {
		return parsedAddCollectionArgs{}, err
	}
	categoryID := normalizeCategoryID(categoryRaw)
	if categoryID == "" {
		return parsedAddCollectionArgs{}, newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			"categoryId 必须是 folder、url 或 file",
			map[string]string{"categoryId": "必须是 folder、url 或 file"},
		)
	}
	groupID, err := requiredStringArgument(args, "groupId", "分组不能为空")
	if err != nil {
		return parsedAddCollectionArgs{}, err
	}

	rawTarget, err := buildTargetForCategory(categoryID, targetText)
	if err != nil {
		return parsedAddCollectionArgs{}, err
	}
	normalizedTarget, err := normalizeCollectionTarget(rawTarget)
	if err != nil {
		return parsedAddCollectionArgs{}, newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			err.Error(),
			map[string]string{"target": err.Error()},
		)
	}

	return parsedAddCollectionArgs{
		categoryID: categoryID,
		groupID:    groupID,
		target:     normalizedTarget,
	}, nil
}

func requiredStringArgument(args map[string]any, field, emptyMessage string) (string, error) {
	raw, exists := args[field]
	if !exists || raw == nil {
		return "", newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			emptyMessage,
			map[string]string{field: emptyMessage},
		)
	}
	text, ok := raw.(string)
	if !ok {
		msg := fmt.Sprintf("%s 必须是字符串", field)
		return "", newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			msg,
			map[string]string{field: msg},
		)
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			emptyMessage,
			map[string]string{field: emptyMessage},
		)
	}
	return trimmed, nil
}

func buildTargetForCategory(categoryID, targetText string) (collectionTarget, error) {
	switch categoryID {
	case "folder":
		return collectionTarget{Kind: "folder", Path: targetText}, nil
	case "file":
		return collectionTarget{Kind: "file", Path: targetText}, nil
	case "url":
		return collectionTarget{Kind: "url", URL: targetText}, nil
	default:
		return collectionTarget{}, newTextSelectionError(
			http.StatusBadRequest,
			"INVALID_ARGUMENT",
			"categoryId 必须是 folder、url 或 file",
			map[string]string{"categoryId": "必须是 folder、url 或 file"},
		)
	}
}

func verifyCategoryGroupExists(svc *service, categoryID, rawGroupID string) error {
	doc, err := svc.readCollections()
	if err != nil {
		return newTextSelectionError(http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
	}
	workspace, _, err := workspaceByID(doc, categoryID)
	if err != nil {
		return newTextSelectionError(http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
	}
	if _, err := normalizeGroupID(rawGroupID, workspace.Groups); err != nil {
		return newTextSelectionError(
			http.StatusNotFound,
			"GROUP_NOT_FOUND",
			fmt.Sprintf("片区「%s」下不存在分组 %s", categoryDisplayLabel(categoryID), rawGroupID),
			map[string]string{"groupId": "所选分组不存在于当前片区，请重新选择"},
		)
	}
	return nil
}

func formatAddCollectionSuccessText(categoryID, groupID string, groups []collectionGroup) string {
	categoryName := categoryDisplayLabel(categoryID)
	for _, group := range groups {
		if group.ID == groupID && strings.TrimSpace(group.Name) != "" {
			return fmt.Sprintf("已添加到收藏集：%s / %s", categoryName, strings.TrimSpace(group.Name))
		}
	}
	return fmt.Sprintf("已添加到收藏集：%s", categoryName)
}

func categoryDisplayLabel(categoryID string) string {
	switch normalizeCategoryID(categoryID) {
	case "folder":
		return "文件夹"
	case "url":
		return "网址"
	case "file":
		return "文件"
	default:
		return "未知片区"
	}
}

func decodeServiceJSONBody(r *http.Request, dst any) *textSelectionError {
	limited := io.LimitReader(r.Body, maxServiceRequestBodyBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return newTextSelectionError(http.StatusBadRequest, "INVALID_REQUEST", "读取请求体失败", nil)
	}
	if len(raw) > maxServiceRequestBodyBytes {
		return newTextSelectionError(http.StatusRequestEntityTooLarge, "INVALID_REQUEST", "请求体过大", nil)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return newTextSelectionError(http.StatusBadRequest, "INVALID_REQUEST", "请求体不是有效 JSON", nil)
	}
	return nil
}

func asTextSelectionError(err error) *textSelectionError {
	var svcErr *textSelectionError
	if errors.As(err, &svcErr) {
		return svcErr
	}
	return newTextSelectionError(http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
}

func writeServiceJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeServiceError(w http.ResponseWriter, err *textSelectionError) {
	writeServiceJSON(w, err.status, map[string]any{"error": err.body})
}
