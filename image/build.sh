#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
#   ./build.sh rpm     build the RPM into ./output/ (rpm-ostree install)
#   ./build.sh image   build a full Bazzite image layer with the RPM baked in
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE_IMAGE="${BASE_IMAGE:-ghcr.io/ublue-os/bazzite-dx:stable}"
# 构建 RPM 只需要与目标系统同版本的 Fedora 容器，不必拉取数 GB 的 Bazzite 镜像。
BUILD_IMAGE="${BUILD_IMAGE:-registry.fedoraproject.org/fedora:45}"
MODE="${1:-rpm}"

case "$MODE" in
    image)
        TAG="${TAG:-localhost/better-bazzite:latest}"
        echo "Building $TAG from $BASE_IMAGE"
        podman build --build-arg "BASE_IMAGE=$BASE_IMAGE" -t "$TAG" "$ROOT/image"
        echo
        echo "Built $TAG. Deploy with:"
        echo "  podman push $TAG <registry>/better-bazzite:latest"
        echo "  sudo rpm-ostree rebase ostree-unverified-registry:<registry>/better-bazzite:latest"
        ;;
    rpm)
        OUT="$ROOT/output"
        mkdir -p "$OUT"
        echo "Building RPM in $BUILD_IMAGE (Fedora mirror: ${FEDORA_MIRROR-ustc}), output: $OUT"
        podman run --rm \
            -e "FEDORA_MIRROR=${FEDORA_MIRROR-https://mirrors.ustc.edu.cn/fedora}" \
            -v "$ROOT:/src:z" -v "$OUT:/out:z" \
            "$BUILD_IMAGE" \
            /src/packaging/build-rpm-in-container.sh /src /out
        echo
        echo "Done. Install into a system layer with:"
        echo "  cd $ROOT && sudo rpm-ostree install ./output/better-bazzite-*.rpm"
        ;;
    *)
        echo "usage: $0 [rpm|image]" >&2
        exit 2
        ;;
esac
