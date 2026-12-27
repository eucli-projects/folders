// Package client only speaks to the configured local Folders service. It never starts an application.
package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"fast-window-folders-cli/internal/config"
	control "fast-window-folders-control"
)

const defaultControlRequestTimeout = 15 * time.Second

func Call(cfg config.Connection, op control.Operation, args control.Args) (control.Reply, error) {
	result := control.Reply{Operation: op.Path, Category: args["category"], ID: args["id"]}
	if cfg.Key == "" {
		return result, errors.New("未配置访问 Key，请在 Folders 设置中开启外部控制并运行 config set")
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d%s%s", cfg.Port, control.BasePath, op.Path)
	method := "GET"
	var body bytes.Buffer
	if op.Mode == control.Read {
		q := url.Values{}
		for k, v := range args {
			q.Set(k, v)
		}
		if len(q) > 0 {
			endpoint += "?" + q.Encode()
		}
	} else {
		method = "POST"
		if err := json.NewEncoder(&body).Encode(args); err != nil {
			return result, err
		}
	}
	req, err := http.NewRequest(method, endpoint, &body)
	if err != nil {
		return result, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Key)
	req.Header.Set("Content-Type", "application/json")
	httpClient := http.Client{Timeout: defaultControlRequestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := httpClient.Do(req)
	if err != nil {
		return result, fmt.Errorf("Folders 服务不可用（127.0.0.1:%d），请启动 Folders 并检查设置中的外部控制与端口：%w", cfg.Port, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return result, fmt.Errorf("服务响应无效 HTTP %d：%w", resp.StatusCode, err)
	}
	if resp.StatusCode != 200 || !result.OK {
		if result.Error == "" {
			return result, fmt.Errorf("服务响应错误 HTTP %d", resp.StatusCode)
		}
		return result, nil
	}
	if result.Operation != op.Path {
		return result, errors.New("响应与请求操作不匹配，请核对 Folders 服务端口")
	}
	return result, nil
}
