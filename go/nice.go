// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

const (
	wrapperSystem = "/usr/libexec/better-bazzite/renice-wrapper"
	wrapperDev    = ".local/libexec/better-bazzite/renice-wrapper"
)

// NiceSetter 通过 sudoers 白名单的 C 包装器提权；守护进程本身没有特权。
type NiceSetter struct {
	wrapper string
	warned  bool
}

func NewNiceSetter() *NiceSetter {
	path := ""
	if executable(wrapperSystem) {
		path = wrapperSystem
	} else if home, err := os.UserHomeDir(); err == nil {
		candidate := home + "/" + wrapperDev
		if executable(candidate) {
			path = candidate
		}
	}
	return &NiceSetter{wrapper: path}
}

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().Perm()&0o111 != 0
}

func (s *NiceSetter) Set(pid, nice int) error {
	// 负 nice 最低只允许 -10；还原时允许 0 或正值。
	if nice < FixedBoostNice {
		nice = FixedBoostNice
	}
	if s.wrapper != "" {
		cmd := exec.Command("sudo", "-n", s.wrapper, strconv.Itoa(pid), strconv.Itoa(nice))
		out, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		return fmt.Errorf("renice-wrapper 失败: %s", string(out))
	}
	if os.Geteuid() == 0 {
		return syscall.Setpriority(syscall.PRIO_PROCESS, pid, nice)
	}
	return fmt.Errorf("找不到 %s 或 ~/.../%s，也没有 sudo 白名单；无法设置负 nice（请先安装本包）",
		wrapperSystem, wrapperDev)
}

func (s *NiceSetter) Warn(err error) {
	if s.warned {
		return
	}
	s.warned = true
	logf("设置优先级失败（后续同类错误不再提示）: %v", err)
}
