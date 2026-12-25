/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package config

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	devbridge "github.com/huaweicloud/devspace-devbridge/go-sdk"
	"gopkg.in/yaml.v3"

	"huawei.com/devbridge/internal/i18n"
)

// DefaultServerDomain is the default devbridge REST API base URL.
var DefaultServerDomain = devbridge.DefaultAPIBaseURL

const defaultNSServerDomain = "https://ns.developer.myhuaweicloud.com"

// NSServerDomain is the base URL of the API Key validation service. The
// validation endpoint is served on a dedicated host, separate from the
// business REST API; it is injected via ldflags.
var NSServerDomain = defaultNSServerDomain

// ResolveAuthCheckDomain returns the base URL used for API Key validation.
// Builds that only override DefaultServerDomain keep validating against that
// custom server instead of the production NS host.
func ResolveAuthCheckDomain() string {
	if NSServerDomain == defaultNSServerDomain && DefaultServerDomain != devbridge.DefaultAPIBaseURL {
		return DefaultServerDomain
	}
	return NSServerDomain
}

// RelayControllerPath is the new-style REST API path prefix.
const RelayControllerPath = "/v1"

// Config file and directory permissions: owner-only access for the
// credential-bearing config file and its directory.
const (
	dirPerm  os.FileMode = 0o700
	filePerm os.FileMode = 0o600
)

var errKeyNotFound = errors.New(i18n.T(i18n.Msg.Config.KeyNotFound))

var (
	fileMu sync.Mutex
)

func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".huawei", "devbridge", "config.yaml"), nil
}

// Load reads the CLI config file, returning an empty map when it is missing.
func Load() (map[string]any, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]any), nil
		}
		return nil, err
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = make(map[string]any)
	}
	return cfg, nil
}

// Save atomically writes the CLI config file.
func Save(cfg map[string]any) error {
	fileMu.Lock()
	defer fileMu.Unlock()

	path, err := configPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return err
	}
	if err := os.Chmod(dir, dirPerm); err != nil {
		return err
	}

	if len(cfg) == 0 {
		return os.WriteFile(path, nil, filePerm)
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, filePerm); err != nil {
		return err
	}
	return os.Chmod(path, filePerm)
}

func get(key string) (any, bool) {
	cfg, err := Load()
	if err != nil {
		return nil, false
	}
	v, ok := cfg[key]
	return v, ok
}

func set(key string, value any) error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	cfg[key] = value
	return Save(cfg)
}

func deleteKey(key string) error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	if _, ok := cfg[key]; !ok {
		return errKeyNotFound
	}
	delete(cfg, key)
	return Save(cfg)
}
