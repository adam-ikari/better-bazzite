// SPDX-License-Identifier: MIT
package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// 安全上限固定为 -10：不允许用户配置 -20 等过度抢占值。
const FixedBoostNice = -10
const FixedPollInterval = 1.0

// Config 与 KDE KCM 写出的 ~/.config/better-bazzite/config.ini 完全兼容。
type Config struct {
	Enabled      bool
	BoostNice    int
	PollInterval float64
	Ignore       map[string]bool
	Path         string
}

func DefaultConfig(path string) Config {
	return Config{
		Enabled:      true,
		BoostNice:    FixedBoostNice,
		PollInterval: FixedPollInterval,
		Ignore: map[string]bool{
			"better-bazzite": true,
			"sudo":           true,
		},
		Path: path,
	}
}

func LoadConfig(path string) Config {
	cfg := DefaultConfig(path)
	file, err := os.Open(path)
	if err != nil {
		return cfg
	}
	defer file.Close()

	section := ""
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if section != "general" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)

		switch key {
		case "enabled":
			if parsed, err := strconv.ParseBool(value); err == nil {
				cfg.Enabled = parsed
			}
		case "ignore":
			cfg.Ignore = make(map[string]bool)
			for _, item := range strings.Split(value, ",") {
				if trimmed := strings.TrimSpace(item); trimmed != "" {
					cfg.Ignore[trimmed] = true
				}
			}
		}
	}
	cfg.BoostNice = FixedBoostNice
	cfg.PollInterval = FixedPollInterval
	return cfg
}

func configMtime(path string) time.Time {
	if info, err := os.Stat(path); err == nil {
		return info.ModTime()
	}
	return time.Time{}
}
