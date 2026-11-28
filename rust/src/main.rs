// SPDX-License-Identifier: MIT
//! Foreground window priority daemon for Bazzite.
//!
//! Focus is detected through KWin's scripting D-Bus interface on Plasma
//! (Wayland and X11), with an xdotool fallback for other X11 desktops.
//! The privileged nice change is delegated to a whitelisted C wrapper.

use std::collections::HashSet;
use std::env;
use std::fs;
use std::io::Write;
use std::path::{Path, PathBuf};
use std::process::Command;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::{self, Receiver, Sender};
use std::time::{Duration, Instant, SystemTime};

use zbus::blocking::Connection;
use zbus::interface;
use zbus::zvariant::ObjectPath;

const BUS_NAME: &str = "org.betterbazzite.Focus";
const FOCUS_PATH: &str = "/org/betterbazzite/Focus";
const FOCUS_IFACE: &str = "org.betterbazzite.Focus";
const KWIN_NAME: &str = "org.kde.KWin";
const FIXED_NICE: i32 = -10;
const CHECK_INTERVAL: Duration = Duration::from_secs(1);
const STATE_CHECK: Duration = Duration::from_millis(250);
const WRAPPER_SYSTEM: &str = "/usr/libexec/better-bazzite/renice-wrapper";
const WRAPPER_DEV_SUFFIX: &str = ".local/libexec/better-bazzite/renice-wrapper";

static STOP: AtomicBool = AtomicBool::new(false);

extern "C" {
    fn signal(sig: i32, handler: usize) -> usize;
    fn geteuid() -> u32;
    fn setpriority(which: i32, who: i32, prio: i32) -> i32;
}

extern "C" fn on_signal(_sig: i32) {
    STOP.store(true, Ordering::SeqCst);
}

fn logln(msg: &str) {
    eprintln!("[better-bazzite] {msg}");
}

fn runtime_dir() -> PathBuf {
    env::var_os("XDG_RUNTIME_DIR")
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("/tmp"))
}

// ---------------------------------------------------------------------------
// Configuration
// ---------------------------------------------------------------------------

#[derive(Clone, Debug)]
struct Config {
    enabled: bool,
    ignore: HashSet<String>,
}

impl Config {
    fn default() -> Self {
        Self {
            enabled: true,
            ignore: ["better-bazzite", "sudo"].iter().map(|s| s.to_string()).collect(),
        }
    }
}

fn load_config(path: &Path) -> Config {
    let mut cfg = Config::default();
    let Ok(text) = fs::read_to_string(path) else {
        return cfg;
    };
    let mut section = String::new();
    for raw in text.lines() {
        let line = raw.trim();
        if line.is_empty() || line.starts_with('#') || line.starts_with(';') {
            continue;
        }
        if line.starts_with('[') && line.ends_with(']') {
            section = line[1..line.len() - 1].trim().to_lowercase();
            continue;
        }
        if section != "general" {
            continue;
        }
        let Some((key, value)) = line.split_once('=') else {
            continue;
        };
        match key.trim().to_lowercase().as_str() {
            "enabled" => cfg.enabled = value.trim().parse().unwrap_or(true),
            "ignore" => {
                cfg.ignore = value
                    .split(',')
                    .map(|s| s.trim().to_string())
                    .filter(|s| !s.is_empty())
                    .collect();
            }
            // boost_nice and poll_interval are intentionally ignored: the
            // daemon always uses the safe fixed values.
            _ => {}
        }
    }
    cfg
}

fn config_mtime(path: &Path) -> Option<SystemTime> {
    fs::metadata(path).ok().and_then(|m| m.modified().ok())
}

// ---------------------------------------------------------------------------
// /proc helpers
// ---------------------------------------------------------------------------

fn proc_comm(pid: i32) -> String {
    let Ok(text) = fs::read_to_string(format!("/proc/{pid}/stat")) else {
        return String::new();
    };
    let Some(open) = text.find('(') else {
        return String::new();
    };
    let Some(close) = text.rfind(')') else {
        return String::new();
    };
    text[open + 1..close].to_string()
}

fn proc_nice(pid: i32) -> Option<i32> {
    let text = fs::read_to_string(format!("/proc/{pid}/stat")).ok()?;
    let close = text.rfind(')')?;
    let fields: Vec<&str> = text[close + 1..].split_whitespace().collect();
    // After ")" come state (field 3) ... nice (field 19): index 16.
    fields.get(16)?.parse().ok()
}

fn proc_alive(pid: i32) -> bool {
    Path::new(&format!("/proc/{pid}")).exists()
}

// ---------------------------------------------------------------------------
// Privileged nice setter
// ---------------------------------------------------------------------------

fn find_wrapper() -> Option<PathBuf> {
    let system = PathBuf::from(WRAPPER_SYSTEM);
    if is_executable(&system) {
        return Some(system);
    }
    let home = env::var_os("HOME").map(PathBuf::from)?;
    let dev = home.join(WRAPPER_DEV_SUFFIX);
    is_executable(&dev).then_some(dev)
}

fn is_executable(path: &Path) -> bool {
    use std::os::unix::fs::PermissionsExt;
    fs::metadata(path)
        .map(|m| m.permissions().mode() & 0o111 != 0)
        .unwrap_or(false)
}

fn set_nice(pid: i32, nice: i32) -> Result<(), String> {
    // Negative nice values are capped at -10; restoring to 0/positive stays
    // possible. This is defense in depth on top of the C wrapper check.
    let nice = nice.max(FIXED_NICE);
    if let Some(wrapper) = find_wrapper() {
        let out = Command::new("sudo")
            .arg("-n")
            .arg(&wrapper)
            .args([pid.to_string(), nice.to_string()])
            .output()
            .map_err(|e| format!("failed to run wrapper: {e}"))?;
        if out.status.success() {
            return Ok(());
        }
        return Err(format!(
            "renice-wrapper failed: {}",
            String::from_utf8_lossy(&out.stderr).trim()
        ));
    }
    if unsafe { geteuid() } == 0 {
        let rc = unsafe { setpriority(0, pid, nice) };
        if rc == 0 {
            return Ok(());
        }
        return Err(format!("setpriority failed: {rc}"));
    }
    Err(format!(
        "no wrapper at {WRAPPER_SYSTEM} or ~/{WRAPPER_DEV_SUFFIX}; cannot set negative nice"
    ))
}

// ---------------------------------------------------------------------------
// Boost manager
// ---------------------------------------------------------------------------

#[derive(Debug)]
struct Manager {
    cfg: Config,
    pid: i32,
    original: i32,
    state_path: PathBuf,
    warned: bool,
}

impl Manager {
    fn new(cfg: Config) -> Self {
        Self {
            cfg,
            pid: -1,
            original: 0,
            state_path: runtime_dir().join("better-bazzite.json"),
            warned: false,
        }
    }

    fn warn(&mut self, err: &str) {
        if !self.warned {
            self.warned = true;
            logln(&format!("setting priority failed (further errors suppressed): {err}"));
        }
    }

    fn on_focus(&mut self, pid: i32) {
        if pid == self.pid {
            return;
        }
        self.restore();
        if !self.cfg.enabled || pid < 2 {
            self.write_state();
            return;
        }
        let comm = proc_comm(pid);
        if self.cfg.ignore.contains(&comm) {
            logln(&format!("skipping {pid} ({comm}): ignored"));
            self.write_state();
            return;
        }
        let Some(original) = proc_nice(pid) else {
            return;
        };
        if original <= FIXED_NICE {
            self.write_state();
            return;
        }
        if let Err(err) = set_nice(pid, FIXED_NICE) {
            self.warn(&err);
            return;
        }
        self.pid = pid;
        self.original = original;
        logln(&format!("boosted pid={pid} ({comm}): nice {original} -> {FIXED_NICE}"));
        self.write_state();
    }

    fn restore(&mut self) {
        if self.pid < 1 {
            return;
        }
        let (pid, original) = (self.pid, self.original);
        self.pid = -1;
        self.original = 0;
        if !proc_alive(pid) {
            self.write_state();
            return;
        }
        if proc_nice(pid) == Some(FIXED_NICE) {
            if let Err(err) = set_nice(pid, original) {
                self.warn(&err);
            } else {
                logln(&format!("restored pid={pid}: nice {FIXED_NICE} -> {original}"));
            }
        }
        self.write_state();
    }

    fn update_config(&mut self, cfg: Config) {
        let enabled = self.cfg.enabled;
        self.cfg = cfg;
        if self.pid > 0 && !self.cfg.enabled {
            let _ = enabled;
            self.restore();
        }
    }

    fn write_state(&self) {
        let boosting = if self.pid > 0 { "boosted" } else { "" };
        let comm = if self.pid > 0 { proc_comm(self.pid) } else { String::new() };
        let nice = if self.pid > 0 { proc_nice(self.pid) } else { None };
        let nice_json = nice.map(|n| n.to_string()).unwrap_or_else(|| "null".into());
        let text = format!(
            "{{\n  \"enabled\": {},\n  \"boost_nice\": {},\n  \"focused_pid\": {},\n  \"focused_comm\": \"{}\",\n  \"focused_nice\": {},\n  \"boosting\": \"{}\"\n}}\n",
            self.cfg.enabled,
            FIXED_NICE,
            self.pid,
            json_escape(&comm),
            nice_json,
            boosting
        );
        let tmp = self.state_path.with_extension("json.tmp");
        if fs::write(&tmp, text).is_ok() {
            let _ = fs::rename(tmp, &self.state_path);
        }
    }
}

fn json_escape(s: &str) -> String {
    let mut out = String::new();
    for c in s.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\n' => out.push_str("\\n"),
            _ => out.push(c),
        }
    }
    out
}

// ---------------------------------------------------------------------------
// Focus providers
// ---------------------------------------------------------------------------

enum FocusEvent {
    Pid(i32),
    Error(String),
}

struct FocusBridge {
    tx: Sender<FocusEvent>,
}

#[interface(name = "org.betterbazzite.Focus")]
impl FocusBridge {
    fn window_pid(&self, value: String) {
        if let Ok(pid) = value.parse::<i32>() {
            if pid > 1 {
                let _ = self.tx.send(FocusEvent::Pid(pid));
            }
        }
    }

    fn error(&self, message: String) {
        let _ = self.tx.send(FocusEvent::Error(message));
    }
}

struct PendingScript {
    path: PathBuf,
    created: Instant,
}

enum Provider {
    Kwin {
        conn: Connection,
        pending: Vec<PendingScript>,
    },
    Xdotool,
}

impl Provider {
    fn connect(tx: Sender<FocusEvent>) -> Result<Self, String> {
        let conn = Connection::session().map_err(|e| format!("session bus: {e}"))?;
        let bridge = FocusBridge { tx };
        conn.object_server()
            .at(FOCUS_PATH, bridge)
            .map_err(|e| format!("export focus object: {e}"))?;
        conn.request_name(BUS_NAME)
            .map_err(|e| format!("request bus name: {e}"))?;

        let has_kwin = conn
            .call_method(
                Some("org.freedesktop.DBus"),
                "/org/freedesktop/DBus",
                Some("org.freedesktop.DBus"),
                "GetNameOwner",
                &(KWIN_NAME,),
            )
            .is_ok();
        if has_kwin {
            logln("focus provider: KWin scripting (Wayland/X11)");
            Ok(Self::Kwin {
                conn,
                pending: Vec::new(),
            })
        } else {
            logln("focus provider: xdotool (X11 fallback)");
            Ok(Self::Xdotool)
        }
    }

    fn name(&self) -> &'static str {
        match self {
            Self::Kwin { .. } => "KWin scripting (Wayland/X11)",
            Self::Xdotool => "xdotool (X11 fallback)",
        }
    }

    fn query(&mut self) -> Result<(), String> {
        match self {
            Self::Xdotool => {
                let out = Command::new("xdotool")
                    .args(["getactivewindow", "getwindowpid"])
                    .output()
                    .map_err(|e| format!("xdotool: {e}"))?;
                if !out.status.success() {
                    return Err("xdotool returned an error".into());
                }
                let pid: i32 = String::from_utf8_lossy(&out.stdout)
                    .trim()
                    .parse()
                    .map_err(|e| format!("xdotool output: {e}"))?;
                Err(format!("__pid:{pid}"))
            }
            Self::Kwin { conn, pending } => {
                pending.retain(|p| {
                    let keep = p.created.elapsed() < Duration::from_secs(4);
                    if !keep {
                        let _ = fs::remove_file(&p.path);
                    }
                    keep
                });
                let name = format!(
                    "bb-focus-{}-{}",
                    std::process::id(),
                    SystemTime::now()
                        .duration_since(SystemTime::UNIX_EPOCH)
                        .unwrap_or_default()
                        .as_nanos()
                );
                let path = env::temp_dir().join(format!("{name}.js"));
                let script = format!(
                    "function bbSend(method, value) {{ callDBus(\"{BUS_NAME}\", \"{FOCUS_PATH}\", \"{FOCUS_IFACE}\", method, String(value)); }}\n\
                     function bbRun() {{ var w = workspace.activeWindow; if (!w) {{ bbSend(\"Error\", \"no active window\"); return; }} bbSend(\"WindowPid\", w.pid); }}\n\
                     try {{ bbRun(); }} catch (e) {{ bbSend(\"Error\", String(e)); }}\n"
                );
                fs::write(&path, script).map_err(|e| format!("write KWin script: {e}"))?;
                let path_str = path.to_string_lossy().to_string();
                let reply = conn
                    .call_method(
                        Some(KWIN_NAME),
                        "/Scripting",
                        Some("org.kde.kwin.Scripting"),
                        "loadScript",
                        &(path_str.as_str(), name.as_str()),
                    )
                    .map_err(|e| format!("loadScript: {e}"))?;
                let id: i32 = reply
                    .body()
                    .deserialize::<i32>()
                    .map_err(|e| format!("loadScript body: {e}"))?;
                let obj_str = format!("/Scripting/Script{id}");
                let obj = ObjectPath::try_from(obj_str.as_str())
                    .map_err(|e| format!("script object path: {e}"))?;
                conn.call_method(
                    Some(KWIN_NAME),
                    obj,
                    Some("org.kde.kwin.Script"),
                    "run",
                    &(),
                )
                .map_err(|e| format!("run script: {e}"))?;
                pending.push(PendingScript {
                    path,
                    created: Instant::now(),
                });
                Ok(())
            }
        }
    }
}

// ---------------------------------------------------------------------------
// Main
// ---------------------------------------------------------------------------

fn parse_args() -> (PathBuf, bool, bool, bool) {
    let mut config = env::var_os("HOME")
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("."))
        .join(".config/better-bazzite/config.ini");
    let mut once = false;
    let mut daemon = false;
    let mut status = false;
    let mut verbose = false;
    let args: Vec<String> = env::args().skip(1).collect();
    let mut i = 0;
    while i < args.len() {
        match args[i].as_str() {
            "--config" => {
                if i + 1 < args.len() {
                    config = PathBuf::from(&args[i + 1]);
                    i += 1;
                }
            }
            "--once" => once = true,
            "--daemon" => daemon = true,
            "--status" => status = true,
            "--verbose" => verbose = true,
            _ => {}
        }
        i += 1;
    }
    let _ = daemon; // daemon is the default mode
    (config, once, status, verbose)
}

fn main() {
    let (config_path, once, status, _verbose) = parse_args();

    if status {
        let path = runtime_dir().join("better-bazzite.json");
        match fs::read_to_string(&path) {
            Ok(text) => print!("{text}"),
            Err(err) => {
                eprintln!("cannot read {}: {err}", path.display());
                std::process::exit(1);
            }
        }
        return;
    }

    unsafe {
        signal(2, on_signal as *const () as usize);
        signal(15, on_signal as *const () as usize);
    }

    let (tx, rx): (Sender<FocusEvent>, Receiver<FocusEvent>) = mpsc::channel();
    let mut provider = match Provider::connect(tx) {
        Ok(p) => p,
        Err(err) => {
            logln(&err);
            std::process::exit(1);
        }
    };
    let cfg = load_config(&config_path);
    let mut manager = Manager::new(cfg);

    logln(&format!(
        "started({}): {}, fixed nice={}, interval={}s",
        if once { "once" } else { "daemon" },
        provider.name(),
        FIXED_NICE,
        CHECK_INTERVAL.as_secs()
    ));

    let mut last_query = Instant::now().checked_sub(CHECK_INTERVAL).unwrap_or_else(Instant::now);
    let mut last_mtime = config_mtime(&config_path);
    let mut last_error = String::new();

    loop {
        if STOP.load(Ordering::SeqCst) {
            manager.restore();
            break;
        }

        match rx.recv_timeout(STATE_CHECK) {
            Ok(FocusEvent::Pid(pid)) => {
                manager.on_focus(pid);
                if once {
                    manager.restore();
                    break;
                }
            }
            Ok(FocusEvent::Error(err)) => {
                if err != last_error {
                    last_error = err.clone();
                    logln(&format!("KWin script error: {err}"));
                }
            }
            Err(mpsc::RecvTimeoutError::Disconnected) => break,
            Err(mpsc::RecvTimeoutError::Timeout) => {}
        }

        let mtime = config_mtime(&config_path);
        if mtime != last_mtime {
            last_mtime = mtime;
            manager.update_config(load_config(&config_path));
            logln("configuration reloaded");
        }

        if last_query.elapsed() >= CHECK_INTERVAL {
            last_query = Instant::now();
            match provider.query() {
                Ok(()) => {}
                Err(err) if err.starts_with("__pid:") => {
                    if let Ok(pid) = err[6..].parse::<i32>() {
                        manager.on_focus(pid);
                        if once {
                            manager.restore();
                            break;
                        }
                    }
                }
                Err(err) => {
                    if err != last_error {
                        last_error = err.clone();
                        logln(&format!("focus query failed: {err}"));
                    }
                }
            }
        }

        if once && last_query.elapsed() > Duration::from_secs(3) {
            manager.restore();
            break;
        }
    }

    let _ = std::io::stdout().flush();
}
