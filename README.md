# better-bazzite

在 Bazzite / Fedora 上使用 sched_ext 的 `scx_lavd` 实现**不公平调度**：
交互和延迟敏感的任务优先获得 CPU，后台任务自动让路。

## 使用

```bash
sudo ./setup.sh
```

脚本会：

1. 写入 `/etc/scx_loader.toml`，默认调度器设为 `scx_lavd`、模式 `Auto`；
2. 启用并启动 `scx_loader.service`，开机自动加载；
3. 立即切换到 `scx_lavd`；
4. 如检测到旧的前台优先级实现 `better-bazzite`，停止其用户服务并移除 RPM。

## 验证

```bash
scxctl get
cat /sys/kernel/sched_ext/state
cat /sys/kernel/sched_ext/root/ops
```

预期输出类似：

```
running Lavd in Auto mode
enabled
lavd_1.1.4_x86_64_unknown_linux_gnu
```

## 切换与回退

```bash
scxctl switch -s scx_bpfland -m auto   # 换用其他 sched_ext 调度器
scxctl stop                            # 临时回到内核默认 EEVDF
sudo systemctl disable --now scx_loader.service   # 取消开机自启
```

## 依赖

- 内核支持 sched_ext（Bazzite 当前内核已支持）
- `scx-scheds`、`scx-tools`（提供 `scx_lavd`、`scxctl`、`scx_loader`）
