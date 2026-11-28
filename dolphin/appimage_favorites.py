#!/usr/bin/python3
# SPDX-License-Identifier: MIT
"""
better-bazzite AppImage 收藏工具（Dolphin 右键菜单调用）。

add    <AppImage...>  生成 ~/.local/share/applications 里的 .desktop，并写入
                      KDE 启动器收藏与任务栏固定列表
remove <AppImage...>  移除对应的 .desktop 及上述两个列表中的条目

KDE Plasma 6 上：
  - 启动器收藏在 ~/.config/kactivitymanagerd-statsrc 的
    [Favorites-org.kde.plasma.kickoff.favorites.instance-*-global] 等组的 ordering=
  - 任务栏固定在 ~/.config/plasma-org.kde.plasma.desktop-appletsrc 的
    icontasks/taskmanager applet 配置里的 launchers=
这里做「定点文本编辑」，不重写整个配置文件，避免破坏用户其它设置。
"""

from __future__ import annotations

import hashlib
import os
import shlex
import subprocess
import sys

DESKTOP_DIR = os.path.join(
    os.environ.get("XDG_DATA_HOME", os.path.expanduser("~/.local/share")),
    "applications",
)
KACTIVITY_FILE = os.path.join(
    os.environ.get("XDG_CONFIG_HOME", os.path.expanduser("~/.config")),
    "kactivitymanagerd-statsrc",
)
APPLETS_FILE = os.path.join(
    os.environ.get("XDG_CONFIG_HOME", os.path.expanduser("~/.config")),
    "plasma-org.kde.plasma.desktop-appletsrc",
)
TASKMANAGER_PLUGINS = {
    "org.kde.plasma.icontasks",
    "org.kde.plasma.taskmanager",
}
APPLET_SECTION = "Containments"


# --------------------------------------------------------------------------
# 工具
# --------------------------------------------------------------------------


def is_appimage(path: str) -> bool:
    """AppImage type 1/2 的 magic 在偏移 8: 'AI\\x01' 或 'AI\\x02'。"""
    try:
        with open(path, "rb") as fh:
            fh.seek(8)
            return fh.read(3) in (b"AI\x01", b"AI\x02")
    except OSError:
        return False


def desktop_id(path: str) -> str:
    digest = hashlib.sha256(os.path.abspath(path).encode("utf-8")).hexdigest()[:12]
    return f"better-bazzite-{digest}.desktop"


def desktop_path(entry_id: str) -> str:
    return os.path.join(DESKTOP_DIR, entry_id)


def entry_id_from_desktop(path: str, original: str) -> bool:
    """检查该 .desktop 是否由本工具为 original 生成。"""
    try:
        with open(path, encoding="utf-8") as fh:
            for line in fh:
                if line.startswith("X-BetterBazzite-AppImage="):
                    return line.split("=", 1)[1].strip() == os.path.abspath(original)
    except OSError:
        pass
    return False


def app_name(path: str) -> str:
    name = os.path.basename(path)
    for suffix in (".AppImage", ".appimage", ".Appimage"):
        if name.endswith(suffix):
            return name[: -len(suffix)]
    return os.path.splitext(name)[0] or name


def quote_exec(path: str) -> str:
    escaped = path.replace("\\", "\\\\").replace('"', '\\"')
    return f'"{escaped}"'


def parse_list(value: str) -> list[str]:
    return [item.strip() for item in value.split(",") if item.strip()]


def join_list(items: list[str]) -> str:
    # 保持首次出现的顺序，去重
    seen: set[str] = set()
    result: list[str] = []
    for item in items:
        if item not in seen:
            seen.add(item)
            result.append(item)
    return ",".join(result)


def add_ids(items: list[str], to_add: set[str], to_remove: set[str]) -> list[str]:
    result = [item for item in items if item not in to_remove]
    result.extend(sorted(to_add))
    return result


def atomic_write(path: str, text: str) -> None:
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".better-bazzite.tmp"
    with open(tmp, "w", encoding="utf-8") as fh:
        fh.write(text)
        fh.flush()
        os.fsync(fh.fileno())
    os.replace(tmp, path)


def read_text(path: str) -> str:
    try:
        with open(path, encoding="utf-8") as fh:
            return fh.read()
    except OSError:
        return ""


def notify(message: str) -> None:
    if shutil_which("notify-send"):
        try:
            subprocess.run(
                ["notify-send", "-a", "better-bazzite", message],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                timeout=5,
            )
        except (OSError, subprocess.SubprocessError):
            pass
    print(f"[better-bazzite] {message}", flush=True)


def shutil_which(name: str) -> str | None:
    for directory in os.environ.get("PATH", "").split(os.pathsep):
        candidate = os.path.join(directory, name)
        if os.path.isfile(candidate) and os.access(candidate, os.X_OK):
            return candidate
    return None


# --------------------------------------------------------------------------
# 定点编辑 KDE 配置
# --------------------------------------------------------------------------


def edit_kactivity(add: set[str], remove: set[str]) -> None:
    text = read_text(KACTIVITY_FILE)
    lines = text.splitlines()
    out: list[str] = []
    in_favorites = False
    touched = False

    for line in lines:
        stripped = line.strip()
        if stripped.startswith("["):
            in_favorites = stripped.startswith(
                "[Favorites-org.kde.plasma.kickoff.favorites."
            )
        if in_favorites and stripped.startswith("ordering="):
            value = line.split("=", 1)[1].strip()
            new_value = join_list(add_ids(parse_list(value), add, remove))
            out.append(f"ordering={new_value}")
            touched = True
        else:
            out.append(line)

    if not touched and add:
        # 全新用户：创建一个全局收藏组
        if out and not out[-1] == "":
            out.append("")
        out.append("[Favorites-org.kde.plasma.kickoff.favorites.instance-3-global]")
        out.append("ordering=" + join_list(sorted(add)))

    atomic_write(KACTIVITY_FILE, "\n".join(out).rstrip() + "\n")


def edit_applets(add: set[str], remove: set[str]) -> None:
    lines = read_text(APPLETS_FILE).splitlines()
    out: list[str] = []
    section = ""
    last_plugin = ""
    in_general = False
    have_launchers = False
    pending_insert = False

    def is_applet_header(name: str) -> bool:
        parts = name[1:-1].split("][")
        return (
            len(parts) == 4
            and parts[0] == APPLET_SECTION
            and parts[1].isdigit()
            and parts[2] == "Applets"
            and parts[3].isdigit()
        )

    for line in lines:
        stripped = line.strip()
        if stripped.startswith("[") and stripped.endswith("]"):
            # 离开上一个配置组时补上缺失的 launchers=
            if pending_insert:
                out.append("launchers=" + join_list(sorted(add)))
                pending_insert = False
            section = stripped
            if is_applet_header(section):
                last_plugin = ""
            in_general = (
                section.endswith("[Configuration][General]")
                and last_plugin in TASKMANAGER_PLUGINS
            )
            have_launchers = False
            if in_general and add:
                pending_insert = True
            out.append(line)
            continue

        if stripped.startswith("plugin="):
            last_plugin = stripped.split("=", 1)[1].strip()
            out.append(line)
            continue

        if in_general and stripped.startswith("launchers="):
            value = line.split("=", 1)[1].strip()
            out.append("launchers=" + join_list(add_ids(parse_list(value), add, remove)))
            have_launchers = True
            pending_insert = False
            continue

        out.append(line)

    if pending_insert:
        out.append("launchers=" + join_list(sorted(add)))

    atomic_write(APPLETS_FILE, "\n".join(out).rstrip() + "\n")


# --------------------------------------------------------------------------
# 动作
# --------------------------------------------------------------------------


def write_desktop(path: str) -> str:
    entry_id = desktop_id(path)
    absolute = os.path.abspath(path)
    content = "\n".join(
        [
            "[Desktop Entry]",
            "Type=Application",
            f"Name={app_name(path)}",
            f"Exec={quote_exec(absolute)}",
            "Icon=application-x-executable",
            "Terminal=false",
            "Categories=Utility;",
            f"X-BetterBazzite-AppImage={absolute}",
            "",
        ]
    )
    atomic_write(desktop_path(entry_id), content)
    os.chmod(desktop_path(entry_id), 0o644)
    return entry_id


def do_add(paths: list[str]) -> None:
    added_ids: set[str] = set()
    for path in paths:
        absolute = os.path.abspath(path)
        if not os.path.isfile(absolute):
            notify(f"找不到文件: {path}")
            continue
        if not is_appimage(absolute):
            notify(f"不是 AppImage，已跳过: {os.path.basename(absolute)}")
            continue
        # AppImage 必须可执行才能运行
        mode = os.stat(absolute).st_mode
        if not mode & 0o111:
            os.chmod(absolute, mode | 0o111)
        added_ids.add(write_desktop(absolute))
        notify(f"已加入收藏: {app_name(absolute)}")

    if not added_ids:
        return

    launcher_ids = {f"applications:{entry_id}" for entry_id in added_ids}
    edit_kactivity(launcher_ids, set())
    edit_applets(launcher_ids, set())

    desktop_db = shutil_which("update-desktop-database")
    if desktop_db:
        try:
            subprocess.run(
                [desktop_db, DESKTOP_DIR],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                timeout=10,
            )
        except (OSError, subprocess.SubprocessError):
            pass
    notify("已固定到启动器收藏与任务栏（如未立即显示，重启 plasmashell 即可）")


def do_remove(paths: list[str]) -> None:
    removed_ids: set[str] = set()
    candidates: set[str] = set()

    try:
        candidates = {
            os.path.join(DESKTOP_DIR, name)
            for name in os.listdir(DESKTOP_DIR)
            if name.startswith("better-bazzite-") and name.endswith(".desktop")
        }
    except OSError:
        pass

    for path in paths:
        absolute = os.path.abspath(path)
        entry_id = desktop_id(absolute)
        for candidate in candidates:
            if os.path.basename(candidate) == entry_id or entry_id_from_desktop(
                candidate, absolute
            ):
                removed_ids.add(os.path.basename(candidate))
                try:
                    os.unlink(candidate)
                except OSError:
                    pass
        notify(f"已从收藏移除: {app_name(absolute)}")

    if not removed_ids:
        return

    launcher_ids = {f"applications:{entry_id}" for entry_id in removed_ids}
    edit_kactivity(set(), launcher_ids)
    edit_applets(set(), launcher_ids)

    desktop_db = shutil_which("update-desktop-database")
    if desktop_db:
        try:
            subprocess.run(
                [desktop_db, DESKTOP_DIR],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                timeout=10,
            )
        except (OSError, subprocess.SubprocessError):
            pass
    notify("已从启动器收藏与任务栏移除")


def main(argv: list[str]) -> int:
    if len(argv) < 2 or argv[1] not in ("add", "remove"):
        print(__doc__, file=sys.stderr)
        return 2
    action = argv[1]
    paths = [os.path.abspath(p) for p in argv[2:]]
    if not paths:
        print("用法: better-bazzite-appimage add|remove <AppImage...>", file=sys.stderr)
        return 2

    if action == "add":
        do_add(paths)
    else:
        do_remove(paths)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
