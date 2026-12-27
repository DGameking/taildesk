// Package config persists the small amount of UI/automation state:
// one default target and whether to auto-connect to it.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const DefaultPort = 7777

type Config struct {
	DefaultTarget string `json:"default_target"`
	AutoConnect   bool   `json:"auto_connect"`
	Port          int    `json:"port,omitempty"`
}

func Dir() (string, error) {
	if v := os.Getenv("TAILDESK_CONFIG_DIR"); v != "" {
		return v, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "taildesk"), nil
}

func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.json"), nil
}

func Load() (Config, error) {
	p, err := Path()
	if err != nil {
		return Config{}, err
	}
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return Config{Port: DefaultPort}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("读取配置失败: %w", err)
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("解析配置失败: %w", err)
	}
	if c.Port == 0 {
		c.Port = DefaultPort
	}
	return c, nil
}

func Save(c Config) error {
	if c.Port == 0 {
		c.Port = DefaultPort
	}
	d, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := filepath.Join(d, ".config.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("写入配置失败: %w", err)
	}
	if err := os.Rename(tmp, filepath.Join(d, "config.json")); err != nil {
		return fmt.Errorf("替换配置失败: %w", err)
	}
	return nil
}
