package command

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	control "fast-window-folders-control"
)

type invocation struct {
	words      []string
	args       control.Args
	configPath string
	json       bool
	help       bool
}

// Global options can occur before or after the operation. Reject duplicate and unknown arguments.
func parse(argv []string, stdin io.Reader) (invocation, error) {
	in := invocation{args: control.Args{}, json: slices.Contains(argv, "--json")}
	usedStdin := false
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		switch arg {
		case "--json":
			continue
		case "--help", "-h":
			in.help = true
			continue
		case "--version", "-v":
			in.words = append(in.words, "version")
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			in.words = append(in.words, arg)
			continue
		}
		if !strings.HasPrefix(arg, "--") {
			return in, fmt.Errorf("不支持 %s", arg)
		}
		key, value, inline := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if !inline {
			if i+1 >= len(argv) || strings.HasPrefix(argv[i+1], "--") {
				return in, fmt.Errorf("--%s 缺少值", key)
			}
			i++
			value = argv[i]
		}
		if value == "" {
			return in, fmt.Errorf("--%s 不能为空", key)
		}
		if key == "config" {
			if in.configPath != "" {
				return in, errors.New("--config 重复")
			}
			in.configPath = value
			continue
		}
		if field, file := strings.CutSuffix(key, "-file"); file {
			if !slices.Contains([]string{"key", "name", "query", "path", "url", "order"}, field) {
				return in, fmt.Errorf("不支持 --%s", key)
			}
			if value == "-" {
				if usedStdin {
					return in, errors.New("一次只能从 stdin 读取一个字段")
				}
				usedStdin = true
			}
			text, err := readText(value, stdin)
			if err != nil {
				return in, fmt.Errorf("--%s: %w", key, err)
			}
			key, value = field, text
		}
		if _, exists := in.args[key]; exists {
			return in, fmt.Errorf("--%s 重复", key)
		}
		in.args[key] = value
	}
	if len(in.words) == 3 && in.words[0] == "item" && in.words[1] == "search" {
		if _, exists := in.args["query"]; exists {
			return in, errors.New("搜索词重复")
		}
		in.args["query"] = in.words[2]
		in.words = in.words[:2]
	}
	return in, nil
}

func readText(path string, stdin io.Reader) (string, error) {
	input := stdin
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer file.Close()
		input = file
	}
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil {
		return "", err
	}
	if len(b) > limit || !utf8.Valid(b) {
		return "", errors.New("需要不超过 1 MiB 的 UTF-8 文本")
	}
	return strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")), nil
}
