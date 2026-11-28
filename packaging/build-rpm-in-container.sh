#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Build the RPM inside the target distribution.
set -euxo pipefail

SRC=${1:-/src}
OUT=${2:-/out}
VERSION=1.0.0
NAME=better-bazzite

# 默认使用国内更快的 Fedora 镜像，并禁用 metalink 的随机选源（官方 metalink
# 经常把请求分到很慢或限流的站点）。可用 FEDORA_MIRROR 覆盖，设为空则用官方源。
FEDORA_MIRROR=${FEDORA_MIRROR-https://mirrors.ustc.edu.cn/fedora}
if [ -n "$FEDORA_MIRROR" ]; then
    # Fedora <=43 把源放在 /etc/yum.repos.d，Fedora >=44 的 dnf5 镜像放在
    # /usr/share/dnf5/repos.d，两处都要改。
    for dir in /etc/yum.repos.d /usr/share/dnf5/repos.d; do
        [ -d "$dir" ] || continue
        sed -i \
            -e 's|^metalink=|#metalink=|' \
            -e "s|^#baseurl=http://download.example/pub/fedora/linux/|baseurl=$FEDORA_MIRROR/|" \
            "$dir"/fedora*.repo 2>/dev/null || true
    done
fi

DNF_OPTS=(
    --setopt=zchunk=False
    --setopt=max_parallel_downloads=10
    --setopt=retries=5
    --setopt=timeout=30
)

dnf "${DNF_OPTS[@]}" clean all || true
DEPS=(
    rpm-build
    gcc
    golang
    cmake
    extra-cmake-modules
    qt6-qtbase-devel
    qt6-qtdeclarative-devel
    kf6-kcoreaddons-devel
    kf6-kconfig-devel
    kf6-kcmutils-devel
)

dnf "${DNF_OPTS[@]}" --disablerepo=fedora-cisco-openh264 install -y \
    --setopt=install_weak_deps=False "${DEPS[@]}"

rm -rf /tmp/rpmbuild "/tmp/$NAME-$VERSION"
mkdir -p /tmp/rpmbuild/{BUILD,RPMS,SOURCES,SPECS,SRPMS}
cp -a "$SRC" "/tmp/$NAME-$VERSION"
tar -C /tmp -czf "/tmp/rpmbuild/SOURCES/$NAME-$VERSION.tar.gz" "$NAME-$VERSION"

rpmbuild -bb --define "_topdir /tmp/rpmbuild" "$SRC/packaging/better-bazzite.spec"

mkdir -p "$OUT"
find /tmp/rpmbuild/RPMS -name "better-bazzite-*.rpm" ! -name "*debug*" \
    -exec cp -v {} "$OUT"/ \;
