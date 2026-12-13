// Package command is the user-facing entry point for folders-cli.
package command

import (
	"errors"
	"fmt"
	"io"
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
	if err := render(stream, reply, in.json); err != nil {
		fmt.Fprintln(stderr, err)
		return environmentError
	}
	return code
}

func execute(in invocation, reply control.Reply) (control.Reply, int, error) {
	done := func(data any) (control.Reply, int, error) {
		reply.OK = true
		reply.Data = data
		return reply, success, nil
	}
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
		return done(text)
	}
	if path == "version" || path == "guide" || strings.HasPrefix(path, "guide/") {
		if len(in.args) > 0 {
			return reply, usageError, errors.New("该命令不接受业务参数")
		}
		if path == "version" {
			v, err := release.Version()
			if err != nil {
				return reply, environmentError, err
			}
			return done("folders-cli " + v)
		}
		text, ok := guides[path]
		if !ok {
			return reply, usageError, errors.New("未知主题，运行 folders-cli guide 查看目录")
		}
		return done(text)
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
		return done(file)
	}
	cfg, err := config.Load(file)
	if err != nil {
		return reply, environmentError, err
	}
	if !known {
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
			return done(cfg.Display(file))
		case "config/clear":
			cfg = config.Connection{Port: control.DefaultPort}
		case "config/set":
		default:
			return reply, usageError, errors.New("未知配置操作，参见 config --help")
		}
		if err := cfg.Save(file); err != nil {
			return reply, environmentError, err
		}
		return done(cfg.Display(file))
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
	return result, success, nil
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
