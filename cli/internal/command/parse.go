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
	words       []string
	args        control.Args
	configPath  string
	outputPath  string
	fileContent string
	hasFile     bool
	json        bool
	help        bool
	force       bool
}

var shortFlags = map[string]string{
	"-c": "category",
	"-g": "group",
	"-i": "id",
	"-n": "name",
	"-t": "type",
	"-u": "url",
	"-p": "path",
	"-q": "query",
	"-k": "container",
	"-s": "source",
	"-e": "expected-version",
	"-x": "x",
	"-y": "y",
	"-o": "output",
}

var fileSupportedFields = []string{"key", "name", "query", "path", "url", "order", "container", "source-group", "items", "data"}

// Global options can occur before or after the operation. Reject duplicate and unknown arguments.
func parse(argv []string, stdin io.Reader) (invocation, error) {
	in := invocation{args: control.Args{}, json: wantsJSON(argv)}
	usedStdin := false
	endOfFlags := false
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if endOfFlags {
			in.words = append(in.words, arg)
			continue
		}
		if arg == "--" {
			endOfFlags = true
			continue
		}
		if consumed := consumeBoolFlag(&in, arg); consumed {
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			in.words = append(in.words, arg)
			continue
		}
		key, value, nextIdx, err := parseOptionToken(argv, i)
		if err != nil {
			return in, err
		}
		i = nextIdx
		if err := assignOption(&in, key, value, stdin, &usedStdin); err != nil {
			return in, err
		}
	}
	if len(in.words) >= 3 && in.words[0] == "item" && in.words[1] == "search" {
		if _, exists := in.args["query"]; exists {
			return in, errors.New("搜索词重复")
		}
		in.args["query"] = strings.Join(in.words[2:], " ")
		in.words = in.words[:2]
	}
	return in, nil
}

func consumeBoolFlag(in *invocation, arg string) bool {
	switch arg {
	case "--json", "-j":
		in.json = true
		return true
	case "--help", "-h":
		in.help = true
		return true
	case "--version", "-v":
		in.words = append(in.words, "version")
		return true
	case "--force", "-f":
		in.force = true
		return true
	default:
		return false
	}
}

func wantsJSON(argv []string) bool {
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			return false
		}
		if arg == "--json" || arg == "-j" {
			return true
		}
		if arg == "--keep-layout" {
			if i+1 < len(argv) && (argv[i+1] == "true" || argv[i+1] == "false") {
				i++
			}
			continue
		}
		if _, ok := shortFlags[arg]; ok {
			i++
			continue
		}
		if strings.HasPrefix(arg, "--") && !strings.Contains(arg, "=") && !isBoolFlag(arg) {
			i++
		}
	}
	return false
}

func isBoolFlag(arg string) bool {
	switch arg {
	case "--json", "-j", "--help", "-h", "--version", "-v", "--force", "-f":
		return true
	default:
		return false
	}
}

func parseOptionToken(argv []string, i int) (string, string, int, error) {
	arg := argv[i]
	if arg == "--keep-layout" {
		if i+1 < len(argv) && (argv[i+1] == "true" || argv[i+1] == "false") {
			return "keep-layout", argv[i+1], i + 1, nil
		}
		return "keep-layout", "true", i, nil
	}
	if longKey, ok := shortFlags[arg]; ok {
		if i+1 >= len(argv) || isReservedFlagToken(argv[i+1]) {
			return "", "", i, fmt.Errorf("%s (--%s) 缺少值", arg, longKey)
		}
		if argv[i+1] == "" {
			return "", "", i, fmt.Errorf("--%s 不能为空", longKey)
		}
		return longKey, argv[i+1], i + 1, nil
	}
	if !strings.HasPrefix(arg, "-") || !strings.HasPrefix(arg, "--") {
		return "", "", i, fmt.Errorf("不支持 %s", arg)
	}
	key, value, inline := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
	if !inline {
		if i+1 >= len(argv) || isReservedFlagToken(argv[i+1]) {
			return "", "", i, fmt.Errorf("--%s 缺少值", key)
		}
		i++
		value = argv[i]
	}
	if value == "" {
		return "", "", i, fmt.Errorf("--%s 不能为空", key)
	}
	return key, value, i, nil
}

func isReservedFlagToken(tok string) bool {
	if tok == "--" || isBoolFlag(tok) {
		return true
	}
	if _, ok := shortFlags[tok]; ok {
		return true
	}
	if !strings.HasPrefix(tok, "--") {
		return false
	}
	name, _, _ := strings.Cut(strings.TrimPrefix(tok, "--"), "=")
	if name == "config" || name == "host" || name == "port" || name == "key" || name == "expected-version" || name == "output" || name == "file" || name == "keep-layout" {
		return true
	}
	if field, ok := strings.CutSuffix(name, "-file"); ok && slices.Contains(fileSupportedFields, field) {
		return true
	}
	for _, op := range control.Operations {
		req, opt := op.Fields()
		if slices.Contains(req, name) || slices.Contains(opt, name) {
			return true
		}
	}
	return false
}

func assignOption(in *invocation, key, value string, stdin io.Reader, usedStdin *bool) error {
	if key == "config" {
		if in.configPath != "" {
			return errors.New("--config 重复")
		}
		in.configPath = value
		return nil
	}
	if key == "output" {
		if in.outputPath != "" {
			return errors.New("--output 重复")
		}
		in.outputPath = value
		return nil
	}
	if key == "file" {
		if in.hasFile {
			return errors.New("--file 重复")
		}
		if value == "-" {
			if *usedStdin {
				return errors.New("一次只能从 stdin 读取一个字段")
			}
			*usedStdin = true
		}
		text, err := readText(value, stdin)
		if err != nil {
			return fmt.Errorf("--file: %w", err)
		}
		in.fileContent = text
		in.hasFile = true
		return nil
	}
	if field, file := strings.CutSuffix(key, "-file"); file {
		if !slices.Contains(fileSupportedFields, field) {
			return fmt.Errorf("不支持 --%s", key)
		}
		if value == "-" {
			if *usedStdin {
				return errors.New("一次只能从 stdin 读取一个字段")
			}
			*usedStdin = true
		}
		text, err := readText(value, stdin)
		if err != nil {
			return fmt.Errorf("--%s: %w", key, err)
		}
		key, value = field, text
	}
	if _, exists := in.args[key]; exists {
		return fmt.Errorf("--%s 重复", key)
	}
	in.args[key] = value
	return nil
}

func readText(path string, stdin io.Reader) (string, error) {
	input := stdin
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer func() { _ = file.Close() }()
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
