package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	envFoldersDataDir = "FOLDERS_DATA_DIR"
	envAppDataDir     = "FW_APP_DATA_DIR"
	envSessionToken   = "FW_APP_SESSION_TOKEN"
	envFoldersPort    = "FOLDERS_BACKEND_PORT"
	envAppPort        = "FW_APP_PORT"
	minUsablePort     = 1024
	maxUsablePort     = 65535
)

type runtimeConfig struct {
	DataDir string
	Token   string
	Port    int
}

func parseRuntimeConfig(args []string, lookupEnv func(string) (string, bool)) (runtimeConfig, error) {
	fs := flag.NewFlagSet("folders-backend", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var flagDataDir string
	var flagToken string
	var flagPort string

	fs.StringVar(&flagDataDir, "data-dir", "", "isolated data directory path")
	fs.StringVar(&flagToken, "token", "", "session token for local websocket auth")
	fs.StringVar(&flagPort, "port", "", "loopback port (0 for ephemeral, or 1024-65535)")

	if err := fs.Parse(args); err != nil {
		return runtimeConfig{}, fmt.Errorf("invalid cli arguments: %w", err)
	}
	if fs.NArg() > 0 {
		return runtimeConfig{}, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

	rawDataDir := resolveStringParam(visited["data-dir"], flagDataDir, lookupEnv, envFoldersDataDir, envAppDataDir)
	if rawDataDir == "" {
		return runtimeConfig{}, errors.New("folders backend missing data dir (-data-dir, FOLDERS_DATA_DIR, or FW_APP_DATA_DIR)")
	}
	absDataDir, err := filepath.Abs(rawDataDir)
	if err != nil {
		return runtimeConfig{}, fmt.Errorf("resolve data dir failed: %w", err)
	}

	rawToken := resolveStringParam(visited["token"], flagToken, lookupEnv, envSessionToken)
	if rawToken == "" {
		return runtimeConfig{}, errors.New("folders backend missing session token (-token or FW_APP_SESSION_TOKEN)")
	}

	port, err := resolvePortParam(visited["port"], flagPort, lookupEnv)
	if err != nil {
		return runtimeConfig{}, err
	}

	return runtimeConfig{
		DataDir: absDataDir,
		Token:   rawToken,
		Port:    port,
	}, nil
}

func resolveStringParam(hasCLI bool, cliVal string, lookupEnv func(string) (string, bool), envKeys ...string) string {
	if hasCLI {
		return strings.TrimSpace(cliVal)
	}
	for _, key := range envKeys {
		if v, ok := lookupEnv(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func resolvePortParam(hasCLI bool, cliVal string, lookupEnv func(string) (string, bool)) (int, error) {
	if hasCLI {
		return parsePortSpec(cliVal, "-port")
	}
	for _, key := range []string{envFoldersPort, envAppPort} {
		if v, ok := lookupEnv(key); ok && strings.TrimSpace(v) != "" {
			return parsePortSpec(v, key)
		}
	}
	return 0, nil
}

func parsePortSpec(raw string, source string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, fmt.Errorf("%s cannot be empty", source)
	}
	port, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: must be an integer", source, raw)
	}
	if port != 0 && (port < minUsablePort || port > maxUsablePort) {
		return 0, fmt.Errorf("invalid %s %d: must be 0 or %d-%d", source, port, minUsablePort, maxUsablePort)
	}
	return port, nil
}
