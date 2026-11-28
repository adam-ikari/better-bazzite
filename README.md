# better-bazzite — 让前台窗口拿到最高实用优先级

一个独立的小项目：**当前获得焦点的窗口进程被提升到固定 nice `-10`，焦点切走时自动还原**。适用于 Bazzite / Fedora KDE Plasma 桌面。

前台优先级守护进程用 **Go** 实现（`go/`，D-Bus 依赖已 vendor）；KDE 设置页是 C++/QML；AppImage 右键菜单工具仍是 Python。

> 为什么是 `-10` 而不是 `-20`：`-20` 会过度抢占系统其他任务（含桌面外壳），`SCHED_FIFO/RR` 实时策略更危险。对交互延迟来说 `-10` 已经足够，且不会饿死系统。

## 原理

1. **焦点检测**
   - KDE Plasma（Wayland 或 X11）：直接调用 KWin 的 scripting D-Bus 接口，临时加载一个 JS 脚本读取 `workspace.activeWindow.pid`，再通过 D-Bus 回传给守护进程。**不依赖 kdotool**。
   - 其他 X11 桌面：回退到 `xdotool getactivewindow getwindowpid`。
   - 非 KDE 的 Wayland 会话：目前不支持（Wayland 没有跨合成器的焦点窗口 API）。
2. **优先级调整**：读取 `/proc/<pid>/stat` 记录原 nice，设置新 nice；焦点变化时检查当前 nice 仍是我们设的值才还原，避免覆盖别的调整。
3. **提权**：守护进程本身**完全以普通用户运行**。它只调用一个白名单化的 C 包装器 `renice-wrapper`（通过 `/etc/sudoers.d/better-bazzite` 允许 wheel 组无密码执行），包装器只接受严格校验的 `<pid> <nice>`，不做任何 shell 解释。
4. **生命周期**：systemd user service，登录图形会话后自动启动；退出时还原上一个进程。

## 安装

### 方式一：RPM 层（推荐）

```bash
cd ~/project/better-bazzite
chmod +x image/build.sh packaging/build-rpm-in-container.sh
./image/build.sh rpm
sudo rpm-ostree install ./output/better-bazzite-1.0.0-*.rpm
systemctl --user restart better-bazzite.service
```

RPM 在与目标系统同版本的 Fedora 容器（默认 `registry.fedoraproject.org/fedora:45`）里构建，不需要拉取数 GB 的 Bazzite 镜像。容器内 dnf 默认走 USTC 镜像并开启并行下载，可用环境变量覆盖（`FEDORA_MIRROR=` 留空则用 Fedora 官方源）：

```bash
FEDORA_MIRROR=https://mirrors.tuna.tsinghua.edu.cn/fedora ./image/build.sh rpm
```

服务会随 `graphical-session.target` 自动启动。

### 方式二：完整镜像层

```bash
./image/build.sh image
# 推送 TAG 后 rebase，见脚本输出
```

### 方式三：开发安装（不进系统层）

```bash
./scripts/install-user.sh
```

会把守护进程装到 `~/.local/bin`，包装器装到 `~/.local/libexec`，并写入指向该路径的 sudoers 规则（需要 sudo）。卸载用 `./scripts/uninstall-user.sh`。

依赖：守护进程是 **Go 编写的静态二进制**（D-Bus 库 `godbus/v5` 已 vendor 进 `go/vendor/`，构建时离线可用），运行时只需要 `sudo`、`systemd`；Python 只用于 AppImage 右键菜单工具。X11 回退还需要 `xdotool`。构建 RPM 需要 `golang`（RPM 会自动带上运行时依赖）。

## 图形设置页面

安装 RPM / 镜像后，在 **系统设置 → 系统 → 前台程序优先级** 可以调整：

- 总开关
- 不提速的进程名列表

优先级固定为安全的 `nice -10`，焦点检查间隔固定为 `1.0 秒`；两项都不允许用户修改。

点击「应用」后守护进程会**自动重载配置**，不需要手动重启服务；手动编辑配置文件同样会被检测到。

## AppImage 右键菜单（Dolphin）

在 Dolphin 里右键 `.AppImage` 文件（可多选），会出现 **AppImage 收藏** 子菜单：

- **固定到收藏与任务栏**
- **从收藏与任务栏移除**

「固定」会做三件事：

1. 在 `~/.local/share/applications/` 生成一个唯一的 `.desktop`（记录 AppImage 路径，必要时自动加可执行位）；
2. 把 `applications:<desktop-id>` 写入 KDE 启动器收藏（`~/.config/kactivitymanagerd-statsrc` 的 `ordering=`）；
3. 把同一 ID 写入任务栏固定列表（`~/.config/plasma-org.kde.plasma.desktop-appletsrc` 里 icontasks/taskmanager 的 `launchers=`）。

「移除」则删除 `.desktop` 并从上述两个列表中清除。脚本只做定点文本编辑，不重写用户的 KDE 配置文件；只处理带 AppImage magic（`AI\x01`/`AI\x02`）的文件。

> 如果固定后没有立即显示，重启 `plasmashell` 即可（KConfig 文件监听在某些版本上不会立刻刷新）。

命令行也可直接用：

```bash
better-bazzite-appimage add /path/to/Foo.AppImage
better-bazzite-appimage remove /path/to/Foo.AppImage
```

## 配置（命令行）

复制示例并编辑：

```bash
mkdir -p ~/.config/better-bazzite
cp /usr/share/better-bazzite/config.ini.example ~/.config/better-bazzite/config.ini
```

守护进程会自动检测配置变化并重载，无需重启服务。

| 选项 | 默认 | 说明 |
| --- | --- | --- |
| `enabled` | `true` | 总开关 |
| `ignore` | `better-bazzite,sudo` | 不提速的进程名（`/proc/<pid>/comm`） |

## 常用命令

```bash
systemctl --user status better-bazzite.service
journalctl --user -u better-bazzite.service -f
better-bazzite --status          # 当前状态（状态文件在 $XDG_RUNTIME_DIR/better-bazzite.json）
better-bazzite --once            # 只查询一次焦点 PID，验证焦点检测是否工作
ps -eo pid,ni,pri,comm | sort -k2 -n | head
```

## 安全说明

- `/etc/sudoers.d/better-bazzite` 只授权一个固定路径的 C 包装器，参数由包装器用 `strtol` 严格校验（pid ≥ 2、nice ∈ [-10, 19]），不接受选项或 shell 元字符。
- wheel 组用户本来就能 sudo 到 root，这条规则主要是省密码；并不是新的提权面。
- 守护进程不监听网络、不读剪贴板、不收集窗口标题，只读取 PID 与 `/proc` 里的 nice/comm。

## 已知限制

- 焦点变化是**轮询**的（默认 1 秒），不是事件驱动，因此有最多一个间隔的延迟。
- 一个窗口对应多个进程时（如浏览器），只提升窗口所属的那个 PID，其子进程不会跟着提升。
- Wayland 下仅支持 KDE Plasma；GNOME 等合成器没有可用的焦点窗口 API。
- 某些程序频繁自己改 nice 时，守护进程可能与它「打架」；把这类程序加入 `ignore`。

## License

MIT，见 [LICENSE](LICENSE)。
