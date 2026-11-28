// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	focusBusName  = "org.betterbazzite.Focus"
	focusPath     = "/org/betterbazzite/Focus"
	focusIface    = "org.betterbazzite.Focus"
	focusBusOwner = "org.kde.KWin"
)

type focusProvider interface {
	Name() string
	Query() error
	Close() error
}

// --------------------------------------------------------------------------
// KWin scripting（Wayland / X11 都可用）
// --------------------------------------------------------------------------

type focusBridge struct {
	provider *KWinProvider
}

func (b *focusBridge) WindowPid(value string) *dbus.Error {
	pid, err := strconv.Atoi(value)
	if err != nil || pid < 1 {
		return nil
	}
	select {
	case b.provider.pidCh <- pid:
	default:
	}
	return nil
}

func (b *focusBridge) Error(message string) *dbus.Error {
	logf("KWin 脚本错误: %s", message)
	return nil
}

type KWinProvider struct {
	conn      *dbus.Conn
	pidCh     chan int
	bridge    *focusBridge
	mu        sync.Mutex
	pending   map[string]string // script name -> temp file path
	lastQuery time.Time
}

func NewKWinProvider(pidCh chan int) (*KWinProvider, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	call := conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, focusBusOwner)
	if call.Err != nil {
		conn.Close()
		return nil, fmt.Errorf("session bus 上没有 %s: %w", focusBusOwner, call.Err)
	}

	p := &KWinProvider{
		conn:    conn,
		pidCh:   pidCh,
		pending: make(map[string]string),
	}
	p.bridge = &focusBridge{provider: p}
	if err := conn.Export(p.bridge, dbus.ObjectPath(focusPath), focusIface); err != nil {
		conn.Close()
		return nil, err
	}
	reply, err := conn.RequestName(focusBusName, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		conn.Close()
		return nil, fmt.Errorf("无法占用 D-Bus 名称 %s: %v (reply=%v)", focusBusName, err, reply)
	}
	return p, nil
}

func (p *KWinProvider) Name() string { return "KWin scripting (Wayland/X11)" }

func (p *KWinProvider) Query() error {
	name := fmt.Sprintf("bb-focus-%d", time.Now().UnixNano())
	file, err := os.CreateTemp("", "bb-focus-*.js")
	if err != nil {
		return err
	}
	script := fmt.Sprintf(`
function bbSend(method, value) {
    callDBus(%q, %q, %q, method, String(value));
}
function bbRun() {
    var w = workspace.activeWindow;
    if (!w) { bbSend("Error", "no active window"); return; }
    bbSend("WindowPid", w.pid);
}
try { bbRun(); } catch (e) { bbSend("Error", String(e)); }
`, focusBusName, focusPath, focusIface)
	if _, err := file.WriteString(script); err != nil {
		file.Close()
		os.Remove(file.Name())
		return err
	}
	file.Close()

	p.mu.Lock()
	p.pending[name] = file.Name()
	p.mu.Unlock()

	var scriptID int32
	err = p.conn.Object(focusBusOwner, "/Scripting").
		Call("org.kde.kwin.Scripting.loadScript", 0, file.Name(), name).
		Store(&scriptID)
	if err != nil || scriptID < 0 {
		p.cleanup(name, file.Name())
		if err != nil {
			return fmt.Errorf("loadScript: %w", err)
		}
		return fmt.Errorf("loadScript 返回 %d", scriptID)
	}

	scriptPath := dbus.ObjectPath(fmt.Sprintf("/Scripting/Script%d", scriptID))
	err = p.conn.Object(focusBusOwner, scriptPath).
		Call("org.kde.kwin.Script.run", 0).Store()
	if err != nil {
		p.cleanup(name, file.Name())
		return fmt.Errorf("run script: %w", err)
	}

	p.lastQuery = time.Now()
	// callDBus 是异步的，稍后再卸载脚本，给 KWin 留出回传时间
	time.AfterFunc(2*time.Second, func() { p.cleanup(name, file.Name()) })
	return nil
}

func (p *KWinProvider) cleanup(name, path string) {
	p.mu.Lock()
	delete(p.pending, name)
	p.mu.Unlock()
	p.conn.Object(focusBusOwner, "/Scripting").
		Call("org.kde.kwin.Scripting.unloadScript", 0, name)
	os.Remove(path)
}

func (p *KWinProvider) Close() error {
	p.mu.Lock()
	pending := make(map[string]string, len(p.pending))
	for k, v := range p.pending {
		pending[k] = v
	}
	p.mu.Unlock()
	for name, path := range pending {
		p.cleanup(name, path)
	}
	return p.conn.Close()
}

// --------------------------------------------------------------------------
// X11 回退
// --------------------------------------------------------------------------

type XdotoolProvider struct {
	pidCh chan int
}

func NewXdotoolProvider(pidCh chan int) (*XdotoolProvider, error) {
	if _, err := exec.LookPath("xdotool"); err != nil {
		return nil, fmt.Errorf("X11 会话但未安装 xdotool")
	}
	return &XdotoolProvider{pidCh: pidCh}, nil
}

func (p *XdotoolProvider) Name() string { return "xdotool (X11)" }

func (p *XdotoolProvider) Query() error {
	out, err := exec.Command("xdotool", "getactivewindow", "getwindowpid").Output()
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		pid, err := strconv.Atoi(strings.TrimSpace(lines[i]))
		if err == nil && pid > 0 {
			select {
			case p.pidCh <- pid:
			default:
			}
			return nil
		}
	}
	return nil
}

func (p *XdotoolProvider) Close() error { return nil }

func makeProvider(pidCh chan int) (focusProvider, error) {
	if provider, err := NewKWinProvider(pidCh); err == nil {
		return provider, nil
	} else {
		logf("KWin 接口不可用: %v", err)
	}
	if os.Getenv("XDG_SESSION_TYPE") != "wayland" && os.Getenv("WAYLAND_DISPLAY") == "" {
		if provider, err := NewXdotoolProvider(pidCh); err == nil {
			return provider, nil
		} else {
			return nil, fmt.Errorf("无法获取焦点窗口: %w", err)
		}
	}
	return nil, fmt.Errorf("未检测到 KWin，也无法使用 xdotool；Wayland 下只支持 KDE Plasma 会话")
}
