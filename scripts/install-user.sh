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

for cmd in python3 gcc sudo systemctl visudo; do
    command -v "$cmd" >/dev/null || { echo "缺少命令: $cmd" >&2; exit 1; }
done
# Python 只用于 AppImage 右键菜单工具；守护进程已是 Go 二进制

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

echo "编译 Go 守护进程 ..."
if command -v go >/dev/null; then
    (cd "$ROOT/go" && go build -mod=vendor -o "$LIBEXEC/better-bazzite" .)
else
    BUILD_TMP="$(mktemp -d)"
    podman run --rm -v "$ROOT:/src:ro,z" -v "$BUILD_TMP:/work:z" \
        registry.fedoraproject.org/fedora:43 bash -c '
        set -e
        dnf install -y golang >/dev/null
        cp -a /src/go /work/go
        cd /work/go && go build -mod=vendor -o /work/better-bazzite .
    '
    install -m 0755 "$BUILD_TMP/better-bazzite" "$LIBEXEC/better-bazzite"
    rm -rf "$BUILD_TMP"
fi
cat > "$BIN/better-bazzite" <<EOF
#!/bin/sh
exec $LIBEXEC/better-bazzite "\$@"
EOF
chmod 0755 "$BIN/better-bazzite"

[[ -f "$CONFIG_DIR/config.ini" ]] || \
    install -m 0644 "$ROOT/config/better-bazzite.conf.example" "$CONFIG_DIR/config.ini"
sed "s|/usr/bin/better-bazzite|$BIN/better-bazzite|" \
    "$ROOT/systemd/better-bazzite.service" > "$UNIT_DIR/better-bazzite.service"

echo "安装 Dolphin AppImage 右键菜单 ..."
install -m 0755 "$ROOT/dolphin/appimage_favorites.py" \
    "$LIBEXEC/appimage_favorites.py"
sed "s|/usr/bin/python3 /usr/libexec/better-bazzite/appimage_favorites.py|/usr/bin/python3 $LIBEXEC/appimage_favorites.py|" \
    "$ROOT/dolphin/better-bazzite-appimage" > "$BIN/better-bazzite-appimage"
chmod 0755 "$BIN/better-bazzite-appimage"
mkdir -p "$HOME/.local/share/kio/servicemenus"
sed -e "s|TryExec=better-bazzite-appimage|TryExec=$BIN/better-bazzite-appimage|" \
    -e "s|Exec=better-bazzite-appimage |Exec=$BIN/better-bazzite-appimage |g" \
    "$ROOT/dolphin/better-bazzite-appimage.desktop" \
    > "$HOME/.local/share/kio/servicemenus/better-bazzite-appimage.desktop"
chmod 0755 "$HOME/.local/share/kio/servicemenus/better-bazzite-appimage.desktop"

systemctl --user daemon-reload
systemctl --user enable --now better-bazzite.service

echo
echo "完成。常用命令："
echo "  systemctl --user status better-bazzite.service"
echo "  better-bazzite --status"
echo "  better-bazzite --once"
echo "  journalctl --user -u better-bazzite.service -f"
