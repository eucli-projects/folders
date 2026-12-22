package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func envLookupFromMap(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		val, ok := values[key]
		return val, ok
	}
}

func TestParseRuntimeConfigPrecedenceCLIOverEnvOverDefault(t *testing.T) {
	appEnvDir := filepath.Join(t.TempDir(), "from-fw-env")
	foldersEnvDir := filepath.Join(t.TempDir(), "from-folders-env")
	cliDir := filepath.Join(t.TempDir(), "from-cli")

	fwEnv := envLookupFromMap(map[string]string{
		envAppDataDir:   appEnvDir,
		envSessionToken: "env-token",
		envAppPort:      "21001",
	})
	cfgFwEnv, err := parseRuntimeConfig(nil, fwEnv)
	if err != nil {
		t.Fatalf("fw env-only config failed: %v", err)
	}
	if cfgFwEnv.DataDir != appEnvDir || cfgFwEnv.Token != "env-token" || cfgFwEnv.Port != 21001 {
		t.Fatalf("unexpected fw env config: %+v", cfgFwEnv)
	}

	bothEnv := envLookupFromMap(map[string]string{
		envFoldersDataDir: foldersEnvDir,
		envAppDataDir:     appEnvDir,
		envSessionToken:   "env-token",
		envFoldersPort:    "21002",
		envAppPort:        "21001",
	})
	cfgFoldersEnv, err := parseRuntimeConfig(nil, bothEnv)
	if err != nil {
		t.Fatalf("folders env config failed: %v", err)
	}
	if cfgFoldersEnv.DataDir != foldersEnvDir || cfgFoldersEnv.Port != 21002 {
		t.Fatalf("expected FOLDERS_* env to beat FW_APP_* env: %+v", cfgFoldersEnv)
	}

	cfgCLI, err := parseRuntimeConfig([]string{
		"-data-dir", cliDir,
		"-token", "cli-token",
		"-port", "21003",
	}, bothEnv)
	if err != nil {
		t.Fatalf("cli override config failed: %v", err)
	}
	if cfgCLI.DataDir != cliDir || cfgCLI.Token != "cli-token" || cfgCLI.Port != 21003 {
		t.Fatalf("unexpected cli override config: %+v", cfgCLI)
	}
}

func TestParseRuntimeConfigDefaultsPortToZeroAndRejectsInvalidValues(t *testing.T) {
	dir := t.TempDir()
	cfg, err := parseRuntimeConfig([]string{"-data-dir", dir, "-token", "tok"}, envLookupFromMap(nil))
	if err != nil {
		t.Fatalf("default port config failed: %v", err)
	}
	if cfg.Port != 0 {
		t.Fatalf("expected default port 0, got %d", cfg.Port)
	}

	invalidCases := [][]string{
		{"-data-dir", dir, "-token", "tok", "-port", "80"},
		{"-data-dir", dir, "-token", "tok", "-port", "70000"},
		{"-data-dir", dir, "-token", "tok", "-port", "abc"},
		{"-data-dir", dir, "-token", "tok", "-port", ""},
		{"-data-dir", dir},
		{"-token", "tok"},
		{"-data-dir", dir, "-token", "tok", "unexpected-positional"},
	}
	for _, args := range invalidCases {
		if _, err := parseRuntimeConfig(args, envLookupFromMap(nil)); err == nil {
			t.Fatalf("expected args %v to fail", args)
		}
	}

	if _, err := parseRuntimeConfig([]string{"-data-dir", dir, "-token", "tok"}, envLookupFromMap(map[string]string{
		envFoldersPort: "500",
	})); err == nil || !strings.Contains(err.Error(), envFoldersPort) {
		t.Fatalf("expected invalid env port error, got %v", err)
	}
}
