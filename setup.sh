#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# 将 Bazzite / Fedora 的 CPU 调度切换为 sched_ext 的 scx_lavd（不公平调度）：
# 交互、延迟敏感的任务优先，后台任务让路。
#
# 用法：sudo ./setup.sh
set -euo pipefail

if [[ ${EUID} -ne 0 ]]; then
    exec sudo -- "$0" "$@"
fi

CONFIG=/etc/scx_loader.toml

require() {
    command -v "$1" >/dev/null 2>&1 || {
        echo "缺少命令：$1" >&2
        echo "请先安装：sudo rpm-ostree install scx-scheds scx-tools" >&2
        exit 1
    }
}

require scxctl
require systemctl

if [[ ! -e /sys/kernel/sched_ext/state ]]; then
    echo "当前内核不支持 sched_ext（/sys/kernel/sched_ext 不存在）。" >&2
    exit 1
fi

echo "== 写入 $CONFIG =="
install -Dm644 /dev/stdin "$CONFIG" <<'EOF'
# scx_loader 开机默认加载的调度器：LAVD 优先照顾交互/延迟敏感任务
default_sched = "scx_lavd"
default_mode = "Auto"
EOF

echo "== 启用并启动 scx_loader =="
systemctl enable --now scx_loader.service

echo "== 加载 scx_lavd =="
if scxctl get 2>/dev/null | grep -qi 'running'; then
    scxctl switch -s scx_lavd -m auto || true
else
    scxctl start -s scx_lavd -m auto || true
fi

# 清理旧的前台优先级实现（如果还装着）
if [[ -n "${SUDO_USER:-}" ]]; then
    runuser -u "$SUDO_USER" -- systemctl --user disable --now better-bazzite.service 2>/dev/null || true
fi
if rpm -q better-bazzite >/dev/null 2>&1 && command -v rpm-ostree >/dev/null 2>&1; then
    echo "== 移除旧的前台优先级 RPM（重启后生效） =="
    rpm-ostree remove better-bazzite || \
        echo "警告：rpm-ostree 事务忙，请稍后手动执行 rpm-ostree remove better-bazzite" >&2
fi

echo
echo "== 完成 =="
scxctl get
printf 'sched_ext: %s\n' "$(cat /sys/kernel/sched_ext/state)"
cat /sys/kernel/sched_ext/root/ops 2>/dev/null || true
