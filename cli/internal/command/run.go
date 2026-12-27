// Package command is the user-facing entry point for folders-cli.
package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	release "fast-window-folders-cli"
	"fast-window-folders-cli/internal/client"
	"fast-window-folders-cli/internal/config"
	control "fast-window-folders-control"
)

const (
	success          = 0
	usageError       = 2
	environmentError = 3
	operationError   = 4
)

func Run(argv []string, stdin io.Reader, out, stderr io.Writer) int {
	in, err := parse(argv, stdin)
	path := strings.Join(in.words, "/")
	reply := control.Reply{Operation: path, Category: in.args["category"], ID: in.args["id"]}
	code := usageError
	if err == nil {
		reply, code, err = execute(in, reply)
	}
	if err != nil {
		reply.OK = false
		reply.Error = err.Error()
	}
	stream := out
	if !reply.OK {
		stream = stderr
	}
	if err := render(stream, reply, in.json, in.outputPath); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return environmentError
	}
	return code
}

func replyDone(reply control.Reply, data any) (control.Reply, int, error) {
	reply.OK = true
	reply.Data = data
	return reply, success, nil
}

func execute(in invocation, reply control.Reply) (control.Reply, int, error) {
	path := reply.Operation
	if len(in.words) > 2 {
		return reply, usageError, errors.New("参数过多，请查看 --help")
	}
	if in.help || path == "" || path == "help" || isSection(path) {
		text, err := help(path)
		if err != nil {
			return reply, usageError, err
		}
		reply.Operation = "help"
		return replyDone(reply, text)
	}
	if in.hasFile {
		if err := applyFileAlias(&in, path); err != nil {
			return reply, usageError, err
		}
	}
	if in.outputPath != "" && path != "layout/export" {
		return reply, usageError, errors.New("--output (-o) 仅支持 layout export")
	}
	if path == "version" || path == "guide" || strings.HasPrefix(path, "guide/") {
		return executeMetaCommand(in, reply, path)
	}
	op, known := control.Lookup(path)
	if !known && !strings.HasPrefix(path, "config/") {
		return reply, usageError, errors.New("未知命令，运行 folders-cli --help 查看用法")
	}
	file, err := config.Path(in.configPath)
	if err != nil {
		return reply, environmentError, err
	}
	if path == "config/path" && len(in.args) == 0 {
		return replyDone(reply, file)
	}
	cfg, err := config.Load(file)
	if err != nil {
		return reply, environmentError, err
	}
	if !known {
		return executeConfigCommand(in, reply, path, file, cfg)
	}
	return executeRemoteOperation(in, reply, op, cfg)
}

func executeMetaCommand(in invocation, reply control.Reply, path string) (control.Reply, int, error) {
	if len(in.args) > 0 {
		return reply, usageError, errors.New("该命令不接受业务参数")
	}
	if path == "version" {
		v, err := release.Version()
		if err != nil {
			return reply, environmentError, err
		}
		return replyDone(reply, "folders-cli "+v)
	}
	text, ok := guides[path]
	if !ok {
		return reply, usageError, errors.New("未知主题，运行 folders-cli guide 查看目录")
	}
	return replyDone(reply, text)
}

func executeConfigCommand(in invocation, reply control.Reply, path, file string, cfg config.Connection) (control.Reply, int, error) {
	if path == "config/set" {
		if len(in.args) == 0 {
			return reply, usageError, errors.New("需要 --port 或 --key")
		}
		if err := cfg.Apply(in.args); err != nil {
			return reply, usageError, err
		}
	}
	if len(in.args) != 0 {
		return reply, usageError, errors.New("不支持的配置参数")
	}
	switch path {
	case "config/show":
		return replyDone(reply, cfg.Display(file))
	case "config/clear":
		cfg = config.Connection{Port: control.DefaultPort}
	case "config/set":
	default:
		return reply, usageError, errors.New("未知配置操作，参见 config --help")
	}
	if err := cfg.Save(file); err != nil {
		return reply, environmentError, err
	}
	return replyDone(reply, cfg.Display(file))
}

func executeRemoteOperation(in invocation, reply control.Reply, op control.Operation, cfg config.Connection) (control.Reply, int, error) {
	if err := cfg.ApplyEnv(os.LookupEnv); err != nil {
		return reply, environmentError, err
	}
	if err := cfg.Apply(in.args); err != nil {
		return reply, usageError, err
	}
	if in.force && in.args["expected-version"] != "" {
		return reply, usageError, errors.New("不能同时指定 --force 和 --expected-version")
	}
	autoVersion := in.force && op.Mode == control.Change
	if autoVersion {
		in.args["expected-version"] = "pending-auto-version"
	}
	if err := op.Validate(in.args); err != nil {
		return reply, usageError, err
	}
	if autoVersion {
		ver, err := fetchCurrentVersion(cfg)
		if err != nil {
			return reply, environmentError, err
		}
		in.args["expected-version"] = ver
	}
	result, err := client.Call(cfg, op, in.args)
	if err != nil {
		return result, environmentError, err
	}
	if !result.OK {
		return result, operationError, nil
	}
	if in.outputPath != "" {
		if err := writeSnapshotFile(in.outputPath, result.Data); err != nil {
			return result, environmentError, fmt.Errorf("写入导出文件失败: %w", err)
		}
	}
	return result, success, nil
}

func applyFileAlias(in *invocation, path string) error {
	var targetField string
	switch path {
	case "layout/import", "layout/restore":
		targetField = "data"
	case "layout/set":
		targetField = "items"
	default:
		return errors.New("--file 仅支持 layout set / import / restore，其余字段请使用 --<字段>-file")
	}
	if _, exists := in.args[targetField]; exists {
		return fmt.Errorf("不能同时指定 --file 和 --%s", targetField)
	}
	in.args[targetField] = in.fileContent
	return nil
}

func writeSnapshotFile(targetPath string, data any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return err
	}
	if dir := filepath.Dir(targetPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(targetPath, buf.Bytes(), 0o600)
}

func fetchCurrentVersion(cfg config.Connection) (string, error) {
	op, _ := control.Lookup("category/list")
	reply, err := client.Call(cfg, op, control.Args{})
	if err != nil {
		return "", err
	}
	if !reply.OK || reply.Version == "" {
		if reply.Error != "" {
			return "", errors.New(reply.Error)
		}
		return "", errors.New("无法获取当前收藏版本")
	}
	return reply.Version, nil
}
