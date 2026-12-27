package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type systemOpenCommand struct {
	Name string
	Args []string
}

func (command systemOpenCommand) start() error {
	if strings.TrimSpace(command.Name) == "" {
		return errors.New("open command is required")
	}
	cmd := exec.Command(command.Name, command.Args...)
	cmd.Env = sanitizedExternalEnv(os.Environ())
	return cmd.Start()
}

func sanitizedExternalEnv(env []string) []string {
	cleaned := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, found := strings.Cut(entry, "=")
		if found && strings.EqualFold(key, webview2UserDataFolderEnv) {
			continue
		}
		cleaned = append(cleaned, entry)
	}
	return cleaned
}

func openCollectionTarget(target collectionTarget) error {
	command, err := openCommandForCollectionTarget(target, runtime.GOOS)
	if err != nil {
		return err
	}
	return command.start()
}

func openCommandForCollectionTarget(target collectionTarget, goos string) (systemOpenCommand, error) {
	normalized, err := normalizeCollectionTarget(target)
	if err != nil {
		return systemOpenCommand{}, err
	}
	switch normalized.Kind {
	case "folder":
		return openCommandForPath(normalized.Path, goos, true)
	case "file":
		return openCommandForPath(normalized.Path, goos, false)
	case "url":
		return openCommandForURL(normalized.URL, goos)
	default:
		return systemOpenCommand{}, fmt.Errorf("unsupported target kind: %s", normalized.Kind)
	}
}

func openCommandForPath(path string, goos string, folder bool) (systemOpenCommand, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return systemOpenCommand{}, errors.New("path is required")
	}
	switch goos {
	case "windows":
		if folder {
			return systemOpenCommand{Name: "explorer", Args: []string{path}}, nil
		}
		return systemOpenCommand{Name: "rundll32", Args: []string{"url.dll,FileProtocolHandler", path}}, nil
	case "darwin":
		return systemOpenCommand{Name: "open", Args: []string{path}}, nil
	default:
		return systemOpenCommand{Name: "xdg-open", Args: []string{path}}, nil
	}
}

func openCommandForURL(rawURL string, goos string) (systemOpenCommand, error) {
	target, err := normalizeCollectionTarget(collectionTarget{Kind: "url", URL: rawURL})
	if err != nil {
		return systemOpenCommand{}, err
	}
	switch goos {
	case "windows":
		return systemOpenCommand{Name: "rundll32", Args: []string{"url.dll,FileProtocolHandler", target.URL}}, nil
	case "darwin":
		return systemOpenCommand{Name: "open", Args: []string{target.URL}}, nil
	default:
		return systemOpenCommand{Name: "xdg-open", Args: []string{target.URL}}, nil
	}
}

func writeJSON(path string, value any) error {
	return writeJSONMode(path, value, 0o644)
}

func writeJSONMode(path string, value any, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	bytes, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(bytes, '\n'), mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func ensureWritable(dir string) error {
	path := filepath.Join(dir, ".fw-folders-write-test")
	if err := os.WriteFile(path, []byte("ok"), 0o644); err != nil {
		return fmt.Errorf("data dir is not writable: %w", err)
	}
	_ = os.Remove(path)
	return nil
}

func trimMax(value string, max int) string {
	value = strings.TrimSpace(value)
	if len([]rune(value)) <= max {
		return value
	}
	return string([]rune(value)[:max])
}

func safeID(value string, max int) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var b strings.Builder
	for _, ch := range strings.ToLower(value) {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			b.WriteRune(ch)
		}
	}
	return trimMax(b.String(), max)
}

func generatedSafeID(prefix string, max int) string {
	id := fmt.Sprintf("%s-%d", safeID(prefix, 16), time.Now().UnixNano())
	return trimMax(id, max)
}

func roundFloat(value float64, precision int) float64 {
	factor := 1.0
	for i := 0; i < precision; i++ {
		factor *= 10
	}
	return float64(int(value*factor+0.5)) / factor
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func nowText() string {
	return time.Now().UTC().Format(time.RFC3339)
}
