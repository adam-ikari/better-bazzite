#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# 开发/测试用：安装到用户目录并启用 user service。
# 正式使用请用 image/build.sh rpm 生成 RPM 装进系统层。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LIBEXEC="$HOME/.local/libexec/better-bazzite"
BIN="$HOME/.local/bin"
UNIT_DIR="$HOME/.config/systemd/user"
CONFIG_DIR="$HOME/.config/better-bazzite"
SUDOERS_FILE="/etc/sudoers.d/better-bazzite"

for cmd in gcc sudo systemctl visudo; do
    command -v "$cmd" >/dev/null || { echo "缺少命令: $cmd" >&2; exit 1; }
done

echo "编译 renice-wrapper ..."
mkdir -p "$LIBEXEC" "$BIN" "$UNIT_DIR" "$CONFIG_DIR"
gcc -O2 -Wall -Wextra -o "$LIBEXEC/renice-wrapper" "$ROOT/helper/renice_wrapper.c"
chmod 0755 "$LIBEXEC/renice-wrapper"

echo "安装 sudoers 白名单 ..."
TMP="$(mktemp)"
cat >"$TMP" <<EOF
# better-bazzite: see $ROOT/sudoers/better-bazzite
%wheel ALL=(root) NOPASSWD: $LIBEXEC/renice-wrapper
EOF
sudo install -m 0440 "$TMP" "$SUDOERS_FILE"
rm -f "$TMP"
if ! visudo -cf "$SUDOERS_FILE" >/dev/null; then
    echo "sudoers 校验失败，请删除 $SUDOERS_FILE 后重试" >&2
    exit 1
fi

echo "编译 Rust 守护进程 ..."
BUILD_TMP="$(mktemp -d)"
if command -v cargo >/dev/null; then
    (cd "$ROOT/rust" && cargo build --release --offline --target-dir "$BUILD_TMP/target")
else
    podman run --rm -v "$ROOT/rust:/src:ro,z" -v "$BUILD_TMP:/work:z" \
        docker.io/library/rust:alpine sh -c \
        'cd /src && cargo build --release --offline --target-dir /work/target'
fi
install -m 0755 "$BUILD_TMP/target/release/better-bazzite" "$LIBEXEC/better-bazzite"
rm -rf "$BUILD_TMP"
cat > "$BIN/better-bazzite" <<EOF
#!/bin/sh
exec $LIBEXEC/better-bazzite "\$@"
EOF
chmod 0755 "$BIN/better-bazzite"

[[ -f "$CONFIG_DIR/config.ini" ]] || \
    install -m 0644 "$ROOT/config/better-bazzite.conf.example" "$CONFIG_DIR/config.ini"
sed "s|/usr/bin/better-bazzite|$BIN/better-bazzite|" \
    "$ROOT/systemd/better-bazzite.service" > "$UNIT_DIR/better-bazzite.service"

systemctl --user daemon-reload
systemctl --user enable --now better-bazzite.service

echo
echo "完成。常用命令："
echo "  systemctl --user status better-bazzite.service"
echo "  better-bazzite --status"
echo "  better-bazzite --once"
echo "  journalctl --user -u better-bazzite.service -f"
