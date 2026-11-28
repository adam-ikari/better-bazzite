// SPDX-License-Identifier: MIT
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type state struct {
	Enabled     bool   `json:"enabled"`
	BoostNice   int    `json:"boost_nice"`
	FocusedPID  int    `json:"focused_pid"`
	FocusedComm string `json:"focused_comm"`
	FocusedNice *int   `json:"focused_nice"`
	Boosting    string `json:"boosting"`
}

// BoostManager 处理「提速当前窗口 / 还原上一个窗口」的状态机。
type BoostManager struct {
	cfg       Config
	setter    *NiceSetter
	pid       int
	original  int
	statePath string
}

func NewBoostManager(cfg Config, setter *NiceSetter) *BoostManager {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		runtimeDir = "/tmp"
	}
	return &BoostManager{
		cfg:       cfg,
		setter:    setter,
		pid:       -1,
		statePath: filepath.Join(runtimeDir, "better-bazzite.json"),
	}
}

func (m *BoostManager) WriteState(boosting string) {
	s := state{
		Enabled:    m.cfg.Enabled,
		BoostNice:  m.cfg.BoostNice,
		FocusedPID: m.pid,
		Boosting:   boosting,
	}
	if m.pid > 0 {
		s.FocusedComm = procComm(m.pid)
		if nice, ok := procNice(m.pid); ok {
			value := nice
			s.FocusedNice = &value
		}
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	tmp := m.statePath + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err == nil {
		_ = os.Rename(tmp, m.statePath)
	}
}

func (m *BoostManager) OnFocus(pid int) {
	if pid == m.pid {
		return
	}
	m.Restore(m.cfg)

	if !m.cfg.Enabled || pid < 2 {
		m.WriteState("")
		return
	}
	comm := procComm(pid)
	if m.cfg.Ignore[comm] {
		logf("跳过 %d (%s): 在 ignore 列表中", pid, comm)
		m.WriteState("")
		return
	}
	original, ok := procNice(pid)
	if !ok {
		return
	}
	if original <= m.cfg.BoostNice {
		m.WriteState("")
		return
	}
	if err := m.setter.Set(pid, m.cfg.BoostNice); err != nil {
		m.setter.Warn(err)
		return
	}
	m.pid = pid
	m.original = original
	logf("提速 pid=%d (%s): nice %d -> %d", pid, comm, original, m.cfg.BoostNice)
	m.WriteState("boosted")
}

// UpdateConfig 在配置变化时先按旧配置还原，再切换到新配置。
func (m *BoostManager) UpdateConfig(cfg Config) {
	old := m.cfg
	m.cfg = cfg
	if m.pid > 0 && (!cfg.Enabled || cfg.BoostNice != old.BoostNice) {
		m.Restore(old)
	}
}

func (m *BoostManager) Restore(cfg Config) {
	if m.pid < 1 {
		return
	}
	pid, original := m.pid, m.original
	m.pid = -1
	m.original = 0

	if !procAlive(pid) {
		m.WriteState("")
		return
	}
	// 只有当前 nice 仍是我们设的值时才还原，避免覆盖别处的调整
	if current, ok := procNice(pid); ok && current == cfg.BoostNice {
		if err := m.setter.Set(pid, original); err != nil {
			m.setter.Warn(err)
		} else {
			logf("还原 pid=%d: nice %d -> %d", pid, cfg.BoostNice, original)
		}
	}
	m.WriteState("")
}
