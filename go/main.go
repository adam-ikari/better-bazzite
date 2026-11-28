// SPDX-License-Identifier: MIT
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

var logger = log.New(os.Stdout, "[better-bazzite] ", 0)

func logf(format string, args ...interface{}) {
	logger.Printf(format, args...)
}

func stateFilePath() string {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		runtimeDir = "/tmp"
	}
	return filepath.Join(runtimeDir, "better-bazzite.json")
}

func main() {
	configPath := flag.String("config", "", "配置文件路径（默认 ~/.config/better-bazzite/config.ini）")
	_ = flag.Bool("daemon", false, "作为守护进程运行（默认）")
	once := flag.Bool("once", false, "只查询一次焦点进程并退出")
	status := flag.Bool("status", false, "打印当前状态")
	_ = flag.Bool("verbose", false, "打印调试信息")
	flag.Parse()

	if *status {
		data, err := os.ReadFile(stateFilePath())
		if err != nil {
			fmt.Println("守护进程未运行（无状态文件）")
		} else {
			fmt.Print(string(data))
		}
		return
	}

	if *configPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		*configPath = home + "/.config/better-bazzite/config.ini"
	}

	cfg := LoadConfig(*configPath)
	setter := NewNiceSetter()
	manager := NewBoostManager(cfg, setter)
	pidCh := make(chan int, 16)

	provider, err := makeProvider(pidCh)
	if err != nil {
		logf("%v", err)
		os.Exit(1)
	}

	mode := "守护进程"
	if *once {
		mode = "单次查询"
	}
	logf("启动(%s): %s，固定 nice=%d，间隔=%.1fs", mode, provider.Name(), cfg.BoostNice, cfg.PollInterval)

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	lastPoll := time.Time{}
	lastMtime := configMtime(cfg.Path)
	queryErrLogged := false

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	for {
		select {
		case pid := <-pidCh:
			manager.OnFocus(pid)
			if *once {
				manager.Restore(manager.cfg)
				_ = provider.Close()
				return
			}

		case <-ticker.C:
			mtime := configMtime(manager.cfg.Path)
			if !mtime.Equal(lastMtime) {
				lastMtime = mtime
				newCfg := LoadConfig(manager.cfg.Path)
				manager.UpdateConfig(newCfg)
				logf("配置已重载: enabled=%t, nice=%d, interval=%.1f",
					newCfg.Enabled, newCfg.BoostNice, newCfg.PollInterval)
			}
			interval := time.Duration(manager.cfg.PollInterval * float64(time.Second))
			if time.Since(lastPoll) >= interval {
				lastPoll = time.Now()
				if err := provider.Query(); err != nil && !queryErrLogged {
					logf("焦点查询失败（后续同类错误不再提示）: %v", err)
					queryErrLogged = true
				}
			}

		case <-sigCh:
			manager.Restore(manager.cfg)
			_ = provider.Close()
			return
		}
	}
}
