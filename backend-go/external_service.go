package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	control "fast-window-folders-control"
)

const externalHost = "127.0.0.1"
const externalSettingsFile = "external-api.json"
const externalShutdownTimeout = 5 * time.Second

type externalSettings struct {
	Enabled bool   `json:"enabled"`
	Port    int    `json:"port"`
	Key     string `json:"apiKey"`
}

type externalStatus struct {
	Settings externalSettings `json:"settings"`
	Running  bool             `json:"running"`
	Error    string           `json:"error,omitempty"`
}

// The lifecycle lock is independent from the collection lock. Never wait on HTTP while holding either.
type externalService struct {
	mu       sync.Mutex
	settings externalSettings
	server   *http.Server
	failure  string
}

func (cfg externalSettings) validate() error {
	if cfg.Port < 1 || cfg.Port > 65535 {
		return errors.New("端口必须是 1–65535 之间的整数")
	}
	if !cfg.Enabled && cfg.Key == "" {
		return nil
	}
	return control.ValidateKey(cfg.Key)
}

func (api *externalService) status() externalStatus {
	api.mu.Lock()
	defer api.mu.Unlock()
	return externalStatus{Settings: api.settings, Running: api.server != nil, Error: api.failure}
}

func (svc *service) externalRPC(method string, params json.RawMessage) (any, error) {
	switch method {
	case "external.status":
		return svc.external.status(), nil
	case "external.generateKey":
		var buf [32]byte
		if _, err := rand.Read(buf[:]); err != nil {
			return nil, err
		}
		return "fdk_" + hex.EncodeToString(buf[:]), nil
	case "external.save":
		var cfg externalSettings
		if err := json.Unmarshal(params, &cfg); err != nil {
			return nil, err
		}
		if err := svc.configureExternal(cfg, true); err != nil {
			return nil, err
		}
		return svc.external.status(), nil
	default:
		return nil, errors.New("未知的外部访问设置操作")
	}
}

func (svc *service) startExternal() {
	cfg := externalSettings{Port: control.DefaultPort}
	raw, err := os.ReadFile(filepath.Join(svc.dataDir, externalSettingsFile))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	} else if err == nil {
		err = json.Unmarshal(raw, &cfg)
	}
	if err == nil {
		err = svc.configureExternal(cfg, false)
	}
	if err != nil {
		svc.external.mu.Lock()
		svc.external.settings = cfg
		svc.external.failure = err.Error()
		svc.external.mu.Unlock()
		log.Printf("folders external API unavailable: %v", err)
	}
}

func (svc *service) configureExternal(cfg externalSettings, persist bool) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	api := &svc.external
	api.mu.Lock()
	previous, err := svc.switchExternalLocked(cfg, persist)
	api.mu.Unlock()
	drainExternal(previous)
	return err
}

// Reserve the new address before persisting. A failed switch leaves the live service intact.
func (svc *service) switchExternalLocked(cfg externalSettings, persist bool) (*http.Server, error) {
	api := &svc.external
	var listener net.Listener
	if cfg.Enabled && (api.server == nil || api.settings.Port != cfg.Port) {
		var err error
		listener, err = net.Listen("tcp4", fmt.Sprintf("%s:%d", externalHost, cfg.Port))
		if err != nil {
			return nil, fmt.Errorf("无法启用端口 %d：%w", cfg.Port, err)
		}
	}
	if persist {
		if err := writeJSONMode(filepath.Join(svc.dataDir, externalSettingsFile), cfg, 0o600); err != nil {
			if listener != nil {
				_ = listener.Close()
			}
			return nil, err
		}
	}
	api.settings = cfg
	api.failure = ""
	old := api.server
	if !cfg.Enabled {
		api.server = nil
		return old, nil
	}
	if listener == nil {
		return nil, nil
	}
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 45 * time.Second}
	server.Handler = svc.externalHandler(server)
	api.server = server
	go api.serve(server, listener)
	log.Printf("folders external API ready http://%s", listener.Addr())
	return old, nil
}

func (api *externalService) serve(server *http.Server, listener net.Listener) {
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		api.mu.Lock()
		defer api.mu.Unlock()
		if api.server == server {
			api.server = nil
			api.failure = err.Error()
			log.Printf("folders external API: %v", err)
		}
	}
}
func (api *externalService) stop() {
	api.mu.Lock()
	old := api.server
	api.server = nil
	api.mu.Unlock()
	drainExternal(old)
}
func drainExternal(server *http.Server) {
	if server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), externalShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("folders external shutdown: %v", err)
	}
}
func (api *externalService) allows(server *http.Server, r *http.Request) bool {
	key := r.Header.Get("X-API-Key")
	if scheme, value, ok := strings.Cut(r.Header.Get("Authorization"), " "); ok && strings.EqualFold(scheme, "Bearer") {
		key = strings.TrimSpace(value)
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	return api.server == server && api.settings.Enabled && key != "" && subtle.ConstantTimeCompare([]byte(key), []byte(api.settings.Key)) == 1
}
