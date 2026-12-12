// Package config 管理当前用户的桌面配置，只有后台服务负责写入
package config

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

const (
	MinSeconds = 10
	MaxSeconds = 3600
	maxBytes   = 64 << 10
)

type Settings struct {
	Version              int `json:"version"`
	CheckIntervalSeconds int `json:"checkIntervalSeconds"`
}

func Default() Settings { return Settings{Version: 1, CheckIntervalSeconds: 60} }
func (s Settings) Interval() time.Duration {
	return time.Duration(s.CheckIntervalSeconds) * time.Second
}
func (s Settings) Valid() bool {
	return s.Version == 1 && s.CheckIntervalSeconds >= MinSeconds && s.CheckIntervalSeconds <= MaxSeconds
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "GXUNetManager", "config.json"), nil
}

var ErrInvalid = errors.New("配置内容无效或版本不匹配")

// Load 仅在缺少文件时初始化，读取失败时保留原文件供用户修复
func Load(path string) (Settings, error) {
	defaults := Default()
	if path == "" {
		return defaults, os.ErrInvalid
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaults, Save(path, defaults)
	}
	if err != nil {
		return defaults, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return defaults, ErrInvalid
	}
	decoder := json.NewDecoder(io.LimitReader(f, maxBytes+1))
	decoder.DisallowUnknownFields()
	var s Settings
	if decoder.Decode(&s) != nil || !s.Valid() || decoder.Decode(new(any)) != io.EOF {
		return defaults, ErrInvalid
	}
	return s, nil
}

// Save 在同一目录完成临时写入和替换，失败时继续使用上次有效配置
func Save(path string, s Settings) error {
	if path == "" || !s.Valid() {
		return ErrInvalid
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	encoder := json.NewEncoder(tmp)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(s)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
