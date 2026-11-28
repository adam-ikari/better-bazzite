#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# 卸载开发安装（不影响 RPM 安装）。
set -euo pipefail

systemctl --user disable --now better-bazzite.service 2>/dev/null || true
rm -f "$HOME/.config/systemd/user/better-bazzite.service"
systemctl --user daemon-reload

rm -f "$HOME/.local/bin/better-bazzite" "$HOME/.local/bin/better-bazzite-appimage"
rm -rf "$HOME/.local/libexec/better-bazzite"
rm -f "$HOME/.local/share/kio/servicemenus/better-bazzite-appimage.desktop"
echo "保留配置目录 $HOME/.config/better-bazzite（如需清理请手动删除）"
echo "请手动删除 /etc/sudoers.d/better-bazzite（需要 sudo rm）"
