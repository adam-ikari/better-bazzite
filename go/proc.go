// SPDX-License-Identifier: MIT
package main

import (
	"os"
	"strconv"
	"strings"
)

func procAlive(pid int) bool {
	_, err := os.Stat("/proc/" + strconv.Itoa(pid))
	return err == nil
}

func procComm(pid int) string {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// procNice 读 /proc/<pid>/stat 的第 19 个字段（nice）。
// comm 字段可能包含空格和括号，所以从最后一个 ')' 之后开始拆。
func procNice(pid int) (int, bool) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, false
	}
	stat := string(data)
	idx := strings.LastIndex(stat, ")")
	if idx < 0 || idx+2 > len(stat) {
		return 0, false
	}
	fields := strings.Fields(stat[idx+2:])
	if len(fields) < 17 {
		return 0, false
	}
	nice, err := strconv.Atoi(fields[16]) // 字段 3 -> 下标 0，因此字段 19 -> 下标 16
	if err != nil {
		return 0, false
	}
	return nice, true
}
