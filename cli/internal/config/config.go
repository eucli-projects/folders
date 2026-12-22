// Package config manages a single portable connection. Multiple files can be selected with --config.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	control "fast-window-folders-control"
)

const (
	EnvConfigPath = "FOLDERS_CLI_CONFIG"
	EnvPort       = "FOLDERS_CLI_PORT"
	EnvKey        = "FOLDERS_CLI_KEY"
)

type Connection struct {
	Port int    `json:"port"`
	Key  string `json:"apiKey"`
}

func Path(override string) (string, error) {
	if override != "" {
		return filepath.Abs(override)
	}
	if envPath := strings.TrimSpace(os.Getenv(EnvConfigPath)); envPath != "" {
		return filepath.Abs(envPath)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "config.json"), nil
}

func Load(path string) (Connection, error) {
	cfg := Connection{Port: control.DefaultPort}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var saved *Connection
	if err := decoder.Decode(&saved); err != nil || saved == nil || decoder.Decode(new(any)) != io.EOF {
		return cfg, fmt.Errorf("配置格式无效：%s", path)
	}
	if saved.Port < 1 || saved.Port > 65535 {
		return cfg, fmt.Errorf("配置中的端口无效：%s", path)
	}
	if saved.Key != "" {
		if err := control.ValidateKey(saved.Key); err != nil {
			return cfg, err
		}
	}
	return *saved, nil
}

// ApplyEnv applies environment overrides (lower priority than CLI flags, higher than config file).
func (c *Connection) ApplyEnv(lookupEnv func(string) (string, bool)) error {
	if rawPort, ok := lookupEnv(EnvPort); ok && strings.TrimSpace(rawPort) != "" {
		port, err := strconv.Atoi(strings.TrimSpace(rawPort))
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("%s 必须是 1–65535 之间的整数", EnvPort)
		}
		c.Port = port
	}
	if rawKey, ok := lookupEnv(EnvKey); ok && strings.TrimSpace(rawKey) != "" {
		key := strings.TrimSpace(rawKey)
		if err := control.ValidateKey(key); err != nil {
			return fmt.Errorf("%s: %w", EnvKey, err)
		}
		c.Key = key
	}
	return nil
}

// Apply consumes only connection flags and never persists a temporary override.
func (c *Connection) Apply(args control.Args) error {
	if host, ok := args["host"]; ok {
		if host != "127.0.0.1" && host != "localhost" {
			return errors.New("--host 只支持本机 127.0.0.1")
		}
		delete(args, "host")
	}
	if s, ok := args["port"]; ok {
		port, err := strconv.Atoi(s)
		if err != nil || port < 1 || port > 65535 {
			return errors.New("--port 必须是 1–65535 之间的整数")
		}
		c.Port = port
		delete(args, "port")
	}
	if key, ok := args["key"]; ok {
		if err := control.ValidateKey(key); err != nil {
			return err
		}
		c.Key = key
		delete(args, "key")
	}
	return nil
}

func (c Connection) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	// Exclusive staging avoids clobbering another config writer's partial output.
	staging := path + ".tmp"
	file, err := os.OpenFile(staging, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(append(data, '\n'))
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(staging, path)
}
func (c Connection) Display(path string) map[string]any {
	masked := ""
	if c.Key != "" {
		masked = "********"
	}
	return map[string]any{"config": path, "host": "127.0.0.1", "port": c.Port, "apiKey": masked}
}
