#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod process_status;
mod redis_dep;

use eframe::egui::{
    self, Color32, CornerRadius, FontData, FontDefinitions, FontFamily, FontId, Margin, Pos2,
    RichText, Stroke, Vec2,
};
use std::collections::{HashMap, VecDeque};
use std::io::{BufRead, BufReader};
use std::net::TcpStream;
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::{Duration, Instant};

#[cfg(windows)]
use std::os::windows::process::CommandExt;

#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x0800_0000;

// Refined Dark Obsidian + MD3 Purple Tonal Palette (no harsh gray outlines)
const BG_CANVAS: Color32 = Color32::from_rgb(0x0E, 0x0C, 0x13);
const BG_SIDEBAR: Color32 = Color32::from_rgb(0x13, 0x11, 0x1A);
const BG_CARD: Color32 = Color32::from_rgb(0x19, 0x16, 0x22);
const BG_CARD_ALT: Color32 = Color32::from_rgb(0x1E, 0x1B, 0x29);
const BG_TERMINAL: Color32 = Color32::from_rgb(0x09, 0x08, 0x0D);
const BG_INPUT: Color32 = Color32::from_rgb(0x12, 0x10, 0x18);

const BORDER_SUBTLE: Color32 = Color32::from_rgba_premultiplied(208, 188, 255, 24);
const BORDER_ACTIVE: Color32 = Color32::from_rgba_premultiplied(208, 188, 255, 68);

const ACCENT: Color32 = Color32::from_rgb(0xC4, 0xA8, 0xFF);
const ACCENT_DARK: Color32 = Color32::from_rgb(0x28, 0x14, 0x52);
const ACCENT_SOFT: Color32 = Color32::from_rgb(0x2E, 0x23, 0x49);
const ACCENT_TEXT: Color32 = Color32::from_rgb(0xEC, 0xE2, 0xFF);

const TEXT_PRIMARY: Color32 = Color32::from_rgb(0xF1, 0xED, 0xF8);
const TEXT_MUTED: Color32 = Color32::from_rgb(0x9E, 0x97, 0xB0);
const TEXT_DIM: Color32 = Color32::from_rgb(0x6E, 0x67, 0x80);

const STATUS_OK: Color32 = Color32::from_rgb(0x63, 0xE6, 0xA2);
const STATUS_OK_BG: Color32 = Color32::from_rgb(0x14, 0x33, 0x24);
const STATUS_WARN: Color32 = Color32::from_rgb(0xF5, 0xC9, 0x6B);
const STATUS_WARN_BG: Color32 = Color32::from_rgb(0x36, 0x2A, 0x14);
const STATUS_ERR: Color32 = Color32::from_rgb(0xF4, 0x8A, 0x8A);
const STATUS_ERR_BG: Color32 = Color32::from_rgb(0x3A, 0x18, 0x1C);
const STATUS_OFF_BG: Color32 = Color32::from_rgb(0x24, 0x21, 0x2E);

fn bold_family() -> FontFamily {
    FontFamily::Name("Bold".into())
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum Tab {
    Control,
    Logs,
    Tests,
    Keys,
    Guide,
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum LogLevel {
    Info,
    Ok,
    Warn,
    Err,
    Out,
}

#[derive(Clone)]
struct LogLine {
    stream: String,
    level: LogLevel,
    text: String,
}

#[derive(Clone)]
struct PortStatus {
    name: &'static str,
    addr: String,
    url: Option<String>,
    desc: &'static str,
    online: bool,
    latency_ms: u128,
}

struct ManagedProc {
    child: Option<Child>,
    pid: Option<u32>,
    last_exit: String,
}

struct SharedState {
    logs: VecDeque<LogLine>,
    procs: HashMap<String, ManagedProc>,
    ports: Vec<PortStatus>,
    running_tasks: HashMap<String, bool>,
    admin_url: String,
    mtproto_addr: String,
    toast: Option<(String, Instant)>,
}

impl SharedState {
    fn push_log(&mut self, stream: &str, level: LogLevel, text: String) {
        let trimmed = text.trim_end_matches(&['\r', '\n'][..]);
        if trimmed.is_empty() {
            return;
        }
        if self.logs.len() >= 2500 {
            self.logs.pop_front();
        }
        self.logs.push_back(LogLine {
            stream: stream.to_string(),
            level,
            text: trimmed.to_string(),
        });
    }

    fn set_toast(&mut self, msg: impl Into<String>) {
        self.toast = Some((msg.into(), Instant::now()));
    }
}

struct MtpSrvApp {
    root_dir: PathBuf,
    state: Arc<Mutex<SharedState>>,
    tab: Tab,
    log_stream: String,
    log_filter: String,
    auto_scroll: bool,
    kb_query: String,
    kb_category: String,
    env_admin_pass: String,
    env_session_key: String,
    env_api_token: String,
    show_secrets: bool,
}

impl MtpSrvApp {
    fn new(cc: &eframe::CreationContext<'_>) -> Self {
        setup_fonts(&cc.egui_ctx);
        setup_theme(&cc.egui_ctx);

        let root_dir = resolve_root_dir();
        let (mtproto_addr, admin_addr, admin_api, bot_api, public_web) =
            resolve_addresses(&root_dir);
        let admin_url = format!("http://{admin_addr}");
        let (redis_addr, _) = resolve_redis(&root_dir);

        let mut procs = HashMap::new();
        procs.insert(
            "mtpsrv".into(),
            ManagedProc {
                child: None,
                pid: None,
                last_exit: String::new(),
            },
        );
        procs.insert(
            "mtpsrv-admin".into(),
            ManagedProc {
                child: None,
                pid: None,
                last_exit: String::new(),
            },
        );

        let mut st = SharedState {
            logs: VecDeque::with_capacity(512),
            procs,
            ports: vec![
                PortStatus {
                    name: "MTProto",
                    addr: mtproto_addr.clone(),
                    url: None,
                    desc: "Клиенты Telegram (TCP / WS)",
                    online: false,
                    latency_ms: 0,
                },
                PortStatus {
                    name: "Веб-админка",
                    addr: admin_addr.clone(),
                    url: Some(admin_url.clone()),
                    desc: "Панель управления mtpsrv",
                    online: false,
                    latency_ms: 0,
                },
                PortStatus {
                    name: "Admin API",
                    addr: admin_api.clone(),
                    url: None,
                    desc: "REST API и giftimport",
                    online: false,
                    latency_ms: 0,
                },
                PortStatus {
                    name: "Bot API",
                    addr: bot_api.clone(),
                    url: Some(format!("http://{bot_api}")),
                    desc: "Локальный Bot API (190+)",
                    online: false,
                    latency_ms: 0,
                },
                PortStatus {
                    name: "Public Web",
                    addr: public_web.clone(),
                    url: Some(format!("http://{public_web}/healthz")),
                    desc: "Ссылки и /healthz",
                    online: false,
                    latency_ms: 0,
                },
                PortStatus {
                    name: "PostgreSQL",
                    addr: "127.0.0.1:15432".into(),
                    url: None,
                    desc: "Основная БД",
                    online: false,
                    latency_ms: 0,
                },
                PortStatus {
                    name: "Redis",
                    addr: redis_addr,
                    url: None,
                    desc: "Кэш и обновления",
                    online: false,
                    latency_ms: 0,
                },
            ],
            running_tasks: HashMap::new(),
            admin_url,
            mtproto_addr,
            toast: None,
        };
        st.push_log(
            "tools",
            LogLevel::Info,
            format!("mtpsrv Control Center готов. Папка: {}", root_dir.display()),
        );

        let state = Arc::new(Mutex::new(st));

        // Background port & child process health poller
        let bg_state = Arc::clone(&state);
        let bg_root = root_dir.clone();
        let bg_ctx = cc.egui_ctx.clone();
        thread::spawn(move || loop {
            let (mtp, adm, api, bot, web) = resolve_addresses(&bg_root);
            let checks = [
                ("MTProto", mtp.clone(), None, "Клиенты Telegram (TCP / WS)"),
                (
                    "Веб-админка",
                    adm.clone(),
                    Some(format!("http://{adm}")),
                    "Панель управления mtpsrv",
                ),
                ("Admin API", api, None, "REST API и giftimport"),
                (
                    "Bot API",
                    bot.clone(),
                    Some(format!("http://{bot}")),
                    "Локальный Bot API (190+)",
                ),
                (
                    "Public Web",
                    web.clone(),
                    Some(format!("http://{web}/healthz")),
                    "Ссылки и /healthz",
                ),
            ];
            let mut results = Vec::with_capacity(7);
            for (name, addr, url, desc) in checks {
                let (online, latency_ms) = probe_tcp(&addr);
                results.push(PortStatus {
                    name,
                    addr,
                    url,
                    desc,
                    online,
                    latency_ms,
                });
            }
            let (pg_addr, pg_ok, pg_ms) =
                probe_first(&["127.0.0.1:15432", "127.0.0.1:5432", "127.0.0.1:55432"]);
            results.push(PortStatus {
                name: "PostgreSQL",
                addr: pg_addr,
                url: None,
                desc: "Основная БД",
                online: pg_ok,
                latency_ms: pg_ms,
            });
            let (rd_addr, rd_password) = resolve_redis(&bg_root);
            let (rd_ok, rd_ms) = redis_dep::ping(&rd_addr, &rd_password);
            results.push(PortStatus {
                name: "Redis",
                addr: rd_addr,
                url: None,
                desc: "Кэш и обновления",
                online: rd_ok,
                latency_ms: rd_ms,
            });

            if let Ok(mut s) = bg_state.lock() {
                s.ports = results;
                s.admin_url = format!("http://{adm}");
                s.mtproto_addr = mtp;
                let names: Vec<String> = s.procs.keys().cloned().collect();
                for name in names {
                    let exited = if let Some(p) = s.procs.get_mut(&name) {
                        if let Some(child) = p.child.as_mut() {
                            match child.try_wait() {
                                Ok(Some(status)) => {
                                    p.child = None;
                                    p.pid = None;
                                    p.last_exit = format!("{status}");
                                    Some(format!("{status}"))
                                }
                                _ => None,
                            }
                        } else {
                            None
                        }
                    } else {
                        None
                    };
                    if let Some(code) = exited {
                        s.push_log(
                            &name,
                            LogLevel::Warn,
                            format!("[launcher] {name} завершился ({code})"),
                        );
                    }
                }
            }
            bg_ctx.request_repaint();
            thread::sleep(Duration::from_millis(1200));
        });

        let env_map = parse_dot_env(&root_dir.join(".env"));
        let env_admin_pass = env_map
            .get("TELESRV_ADMIN_UI_PASSWORD")
            .cloned()
            .filter(|v| !v.trim().is_empty())
            .unwrap_or_else(generate_random_password);
        let env_session_key = env_map
            .get("TELESRV_ADMIN_SESSION_KEY")
            .cloned()
            .filter(|v| !v.trim().is_empty())
            .unwrap_or_else(generate_hex_key);
        let env_api_token = env_map
            .get("TELESRV_ADMIN_API_TOKEN")
            .cloned()
            .filter(|v| !v.trim().is_empty())
            .unwrap_or_else(generate_hex_key);

        Self {
            root_dir,
            state,
            tab: Tab::Control,
            log_stream: "all".into(),
            log_filter: String::new(),
            auto_scroll: true,
            kb_query: String::new(),
            kb_category: "Все".into(),
            env_admin_pass,
            env_session_key,
            env_api_token,
            show_secrets: false,
        }
    }

    fn start_proc(&self, name: &str) {
        let bin_name = match name {
            "mtpsrv" => "mtpsrv.exe",
            "mtpsrv-admin" => "mtpsrv-admin.exe",
            _ => return,
        };
        let (mtp, adm, api, bot, web) = resolve_addresses(&self.root_dir);
        let endpoints = if name == "mtpsrv" {
            vec![mtp, api, bot, web]
        } else {
            vec![adm]
        };
        if let Some(addr) = endpoints.iter().find(|addr| probe_tcp(addr).0) {
            let msg = format!("{name}: порт {addr} уже занят работающим процессом.");
            if let Ok(mut s) = self.state.lock() {
                s.push_log(name, LogLevel::Warn, msg.clone());
                s.set_toast(msg);
            }
            return;
        }
        if name == "mtpsrv" {
            let (addr, password) = resolve_redis(&self.root_dir);
            if !redis_dep::ping(&addr, &password).0 {
                if redis_dep::is_native_dev_service(&addr) {
                    if let Ok(mut s) = self.state.lock() {
                        s.push_log(
                            "tools",
                            LogLevel::Info,
                            format!("[launcher] Redis {addr} не отвечает; запускаю службу Memurai."),
                        );
                    }
                    try_start_local_redis(&addr, &password);
                }
                if !redis_dep::ping(&addr, &password).0 {
                    let msg = redis_dep::unavailable_message(&addr);
                    if let Ok(mut s) = self.state.lock() {
                        s.push_log(name, LogLevel::Err, msg.clone());
                        s.set_toast(msg);
                    }
                    return;
                }
            }
        }
        if (name == "mtpsrv" || name == "mtpsrv-admin")
            && self.root_dir.join("data\\pgdata\\PG_VERSION").exists()
            && !probe_tcp("127.0.0.1:15432").0
        {
            let pg_ctl = PathBuf::from(r"C:\Program Files\PostgreSQL\17\bin\pg_ctl.exe");
            if pg_ctl.exists() {
                if let Ok(mut s) = self.state.lock() {
                    s.push_log(
                        "tools",
                        LogLevel::Info,
                        "[launcher] автозапуск локального PostgreSQL 17 (:15432)...".into(),
                    );
                }
                let mut pg = Command::new(&pg_ctl);
                pg.args([
                    "-D",
                    &self.root_dir.join("data\\pgdata").to_string_lossy(),
                    "-l",
                    &self.root_dir.join("data\\postgres.log").to_string_lossy(),
                    "-o",
                    "-p 15432 -h 127.0.0.1",
                    "start",
                ])
                .stdin(Stdio::null())
                .stdout(Stdio::null())
                .stderr(Stdio::null());
                hide_window(&mut pg);
                let _ = pg.status();
            }
        }
        let bin_path = self.root_dir.join("bin").join(bin_name);
        if !bin_path.exists() {
            if let Ok(mut s) = self.state.lock() {
                s.set_toast(format!("Не найден {}", bin_path.display()));
                s.push_log(
                    name,
                    LogLevel::Err,
                    format!("Бинарник не найден: {}", bin_path.display()),
                );
            }
            return;
        }
        let mut cmd = Command::new(&bin_path);
        cmd.current_dir(&self.root_dir)
            .stdout(Stdio::piped())
            .stderr(Stdio::piped());
        apply_env(&mut cmd, &self.root_dir);
        hide_window(&mut cmd);

        let mut s = self.state.lock().unwrap();
        if s.procs.get(name).and_then(|p| p.pid).is_some() {
            s.set_toast(format!("{name} уже запущен"));
            return;
        }
        match cmd.spawn() {
            Ok(mut child) => {
                let pid = child.id();
                let stdout = child.stdout.take();
                let stderr = child.stderr.take();
                if let Some(p) = s.procs.get_mut(name) {
                    p.child = Some(child);
                    p.pid = Some(pid);
                    p.last_exit.clear();
                }
                s.push_log(
                    name,
                    LogLevel::Ok,
                    format!("[launcher] {name} запущен (PID {pid})"),
                );
                s.set_toast(format!("{name} запущен (PID {pid})"));
                drop(s);

                if let Some(out) = stdout {
                    spawn_log_reader(Arc::clone(&self.state), name.to_string(), out, false);
                }
                if let Some(err) = stderr {
                    spawn_log_reader(Arc::clone(&self.state), name.to_string(), err, true);
                }
            }
            Err(e) => {
                s.push_log(name, LogLevel::Err, format!("Ошибка запуска {name}: {e}"));
                s.set_toast(format!("Ошибка запуска {name}"));
            }
        }
    }

    fn stop_proc(&self, name: &str) {
        let pid_opt = {
            let mut s = self.state.lock().unwrap();
            if let Some(p) = s.procs.get_mut(name) {
                let pid = p.pid.take();
                if let Some(mut child) = p.child.take() {
                    let _ = child.kill();
                    let _ = child.wait();
                }
                p.last_exit = "остановлен".into();
                pid
            } else {
                None
            }
        };
        if let Some(pid) = pid_opt {
            #[cfg(windows)]
            {
                let mut tk = Command::new("taskkill");
                tk.args(["/PID", &pid.to_string(), "/T", "/F"]);
                hide_window(&mut tk);
                let _ = tk.output();
            }
            if let Ok(mut s) = self.state.lock() {
                s.push_log(
                    name,
                    LogLevel::Info,
                    format!("[launcher] {name} (PID {pid}) остановлен"),
                );
                s.set_toast(format!("{name} остановлен"));
            }
        }
    }

    fn run_task(&mut self, action: &str, switch_to_stream: Option<&str>) {
        if let Some(stream) = switch_to_stream {
            self.tab = Tab::Logs;
            self.log_stream = stream.to_string();
        }
        if action == "init_env" {
            let dst = self.root_dir.join(".env");
            let src = self.root_dir.join(".env.example");
            let mut s = self.state.lock().unwrap();
            if dst.exists() {
                s.push_log("tools", LogLevel::Info, ".env уже существует".into());
                s.set_toast(".env уже есть");
            } else if let Err(e) = std::fs::copy(&src, &dst) {
                s.push_log(
                    "tools",
                    LogLevel::Err,
                    format!("Не удалось создать .env: {e}"),
                );
                s.set_toast("Ошибка создания .env");
            } else {
                let pw = generate_random_password();
                let sk = generate_hex_key();
                let tok = generate_hex_key();
                let _ = save_env_updates(
                    &dst,
                    &[
                        ("TELESRV_ADMIN_UI_PASSWORD", &pw),
                        ("TELESRV_ADMIN_SESSION_KEY", &sk),
                        ("TELESRV_ADMIN_API_TOKEN", &tok),
                    ],
                );
                self.env_admin_pass = pw;
                self.env_session_key = sk;
                self.env_api_token = tok;
                s.push_log(
                    "tools",
                    LogLevel::Ok,
                    "Создан .env со случайным паролем админки и ключами".into(),
                );
                s.set_toast("Создан .env со случайным паролем");
            }
            return;
        }

        let stream = if action.starts_with("test_") || action == "probe_ports" {
            "tests"
        } else {
            "tools"
        };

        {
            let mut s = self.state.lock().unwrap();
            if *s.running_tasks.get(action).unwrap_or(&false) {
                s.set_toast("Задача уже выполняется");
                return;
            }
            s.running_tasks.insert(action.to_string(), true);
        }

        let state = Arc::clone(&self.state);
        let root = self.root_dir.clone();
        let act = action.to_string();
        let stream_name = stream.to_string();

        thread::spawn(move || {
            if act == "probe_ports" {
                let (mtp, adm, api, bot, web) = resolve_addresses(&root);
                if let Ok(mut s) = state.lock() {
                    s.push_log(
                        &stream_name,
                        LogLevel::Info,
                        ">>> Проверка всех портов mtpsrv".into(),
                    );
                }
                for (label, addr) in [
                    ("MTProto", mtp),
                    ("Веб-админка", adm),
                    ("Admin API", api),
                    ("Bot API", bot),
                    ("Public Web", web),
                ] {
                    let (ok, ms) = probe_tcp(&addr);
                    if let Ok(mut s) = state.lock() {
                        if ok {
                            s.push_log(
                                &stream_name,
                                LogLevel::Ok,
                                format!("[OK] {label} ({addr}) — {ms} ms"),
                            );
                        } else {
                            s.push_log(
                                &stream_name,
                                LogLevel::Err,
                                format!("[OFF] {label} ({addr}) не отвечает"),
                            );
                        }
                    }
                }
                if let Ok(mut s) = state.lock() {
                    s.push_log(&stream_name, LogLevel::Info, "<<< Проверка завершена".into());
                    s.running_tasks.remove(&act);
                }
                return;
            }

            let env_map = parse_dot_env(&root.join(".env"));
            let (label, program, args): (&str, String, Vec<String>) = match act.as_str() {
                "pg_local_start" => (
                    "Локальный PostgreSQL 17 (:15432)",
                    r"C:\Program Files\PostgreSQL\17\bin\pg_ctl.exe".into(),
                    vec![
                        "-D".into(),
                        root.join("data\\pgdata").to_string_lossy().into(),
                        "-l".into(),
                        root.join("data\\postgres.log").to_string_lossy().into(),
                        "-o".into(),
                        "-p 15432 -h 127.0.0.1".into(),
                        "start".into(),
                    ],
                ),
                "docker_up" => (
                    "docker compose up -d",
                    "docker".into(),
                    vec![
                        "compose".into(),
                        "-f".into(),
                        "deploy\\docker-compose.yml".into(),
                        "up".into(),
                        "-d".into(),
                    ],
                ),
                "docker_down" => (
                    "docker compose down",
                    "docker".into(),
                    vec![
                        "compose".into(),
                        "-f".into(),
                        "deploy\\docker-compose.yml".into(),
                        "down".into(),
                    ],
                ),
                "list_badges" => (
                    "mtpsrv-verifymark -list-badges",
                    root.join("bin\\mtpsrv-verifymark.exe")
                        .to_string_lossy()
                        .into(),
                    vec!["-list-badges".into()],
                ),
                "giftimport_dry" => {
                    let mut a = vec![
                        "-dry-run".into(),
                        "-dir".into(),
                        "data\\official-gifts".into(),
                    ];
                    if let Some(tok) = env_map.get("TELESRV_ADMIN_API_TOKEN") {
                        a.push("-token".into());
                        a.push(tok.clone());
                    }
                    (
                        "mtpsrv-giftimport -dry-run",
                        root.join("bin\\mtpsrv-giftimport.exe")
                            .to_string_lossy()
                            .into(),
                        a,
                    )
                }
                "giftimport_regular" => {
                    let mut a = vec![
                        "-regular-only".into(),
                        "-dir".into(),
                        "data\\official-gifts".into(),
                    ];
                    if let Some(tok) = env_map.get("TELESRV_ADMIN_API_TOKEN") {
                        a.push("-token".into());
                        a.push(tok.clone());
                    }
                    (
                        "mtpsrv-giftimport -regular-only",
                        root.join("bin\\mtpsrv-giftimport.exe")
                            .to_string_lossy()
                            .into(),
                        a,
                    )
                }
                "giftimport_all" => {
                    let mut a = vec!["-dir".into(), "data\\official-gifts".into()];
                    if let Some(tok) = env_map.get("TELESRV_ADMIN_API_TOKEN") {
                        a.push("-token".into());
                        a.push(tok.clone());
                    }
                    (
                        "mtpsrv-giftimport (все 151)",
                        root.join("bin\\mtpsrv-giftimport.exe")
                            .to_string_lossy()
                            .into(),
                        a,
                    )
                }
                "test_botapi" => (
                    "go test Bot API",
                    "go".into(),
                    vec![
                        "test".into(),
                        "-v".into(),
                        "-count=1".into(),
                        "./internal/botapi".into(),
                        "-run".into(),
                        "TestExtendedBotAPIMethods".into(),
                    ],
                ),
                "test_badges" => (
                    "go test Major/Hold Badges",
                    "go".into(),
                    vec![
                        "test".into(),
                        "-v".into(),
                        "-count=1".into(),
                        "./internal/app/files".into(),
                        "-run".into(),
                        "TestSeedVerificationBadges".into(),
                    ],
                ),
                "test_giftfetch" => (
                    "go test giftfetch",
                    "go".into(),
                    vec![
                        "test".into(),
                        "-v".into(),
                        "-count=1".into(),
                        "./cmd/giftfetch".into(),
                    ],
                ),
                "test_stargifts" => (
                    "go test Star Gifts RPC",
                    "go".into(),
                    vec![
                        "test".into(),
                        "-count=1".into(),
                        "./internal/rpc".into(),
                        "-run".into(),
                        "StarGift".into(),
                    ],
                ),
                "test_admin" => (
                    "go test Admin",
                    "go".into(),
                    vec![
                        "test".into(),
                        "-count=1".into(),
                        "./cmd/telesrv-admin".into(),
                    ],
                ),
                _ => {
                    if let Ok(mut s) = state.lock() {
                        s.running_tasks.remove(&act);
                    }
                    return;
                }
            };

            if let Ok(mut s) = state.lock() {
                s.push_log(&stream_name, LogLevel::Info, format!(">>> {label}"));
            }
            let mut cmd = Command::new(&program);
            cmd.args(&args)
                .current_dir(&root)
                .stdout(Stdio::piped())
                .stderr(Stdio::piped());
            apply_env(&mut cmd, &root);
            hide_window(&mut cmd);

            match cmd.spawn() {
                Ok(mut child) => {
                    let t1 = child.stdout.take().map(|r| {
                        spawn_log_reader_join(Arc::clone(&state), stream_name.clone(), r, false)
                    });
                    let t2 = child.stderr.take().map(|r| {
                        spawn_log_reader_join(Arc::clone(&state), stream_name.clone(), r, true)
                    });
                    if let Some(h) = t1 {
                        let _ = h.join();
                    }
                    if let Some(h) = t2 {
                        let _ = h.join();
                    }
                    match child.wait() {
                        Ok(st) if st.success() => {
                            if let Ok(mut s) = state.lock() {
                                s.push_log(&stream_name, LogLevel::Ok, format!("<<< {label}: PASS"));
                                s.set_toast(format!("{label}: готово"));
                            }
                        }
                        Ok(st) => {
                            if let Ok(mut s) = state.lock() {
                                s.push_log(
                                    &stream_name,
                                    LogLevel::Err,
                                    format!("<<< {label}: FAIL ({st})"),
                                );
                                s.set_toast(format!("{label}: ошибка"));
                            }
                        }
                        Err(e) => {
                            if let Ok(mut s) = state.lock() {
                                s.push_log(&stream_name, LogLevel::Err, format!("<<< {label}: {e}"));
                            }
                        }
                    }
                }
                Err(e) => {
                    if let Ok(mut s) = state.lock() {
                        s.push_log(
                            &stream_name,
                            LogLevel::Err,
                            format!("Не удалось запустить {label}: {e}"),
                        );
                        s.set_toast(format!("Ошибка запуска {label}"));
                    }
                }
            }
            if let Ok(mut s) = state.lock() {
                s.running_tasks.remove(&act);
            }
        });
    }
}

impl Drop for MtpSrvApp {
    fn drop(&mut self) {
        self.stop_proc("mtpsrv-admin");
        self.stop_proc("mtpsrv");
    }
}

impl eframe::App for MtpSrvApp {
    fn update(&mut self, ctx: &egui::Context, _frame: &mut eframe::Frame) {
        ctx.request_repaint_after(Duration::from_millis(500));

        let (admin_url, mtproto_addr, ports, proc_mtp, proc_adm, toast, log_count) = {
            let mut s = self.state.lock().unwrap();
            let toast = s.toast.as_ref().and_then(|(m, t)| {
                if t.elapsed() < Duration::from_secs(3) {
                    Some(m.clone())
                } else {
                    None
                }
            });
            if toast.is_none() {
                s.toast = None;
            }
            let pm = s
                .procs
                .get("mtpsrv")
                .map(|p| (p.pid, p.last_exit.clone()))
                .unwrap_or((None, String::new()));
            let pa = s
                .procs
                .get("mtpsrv-admin")
                .map(|p| (p.pid, p.last_exit.clone()))
                .unwrap_or((None, String::new()));
            (
                s.admin_url.clone(),
                s.mtproto_addr.clone(),
                s.ports.clone(),
                pm,
                pa,
                toast,
                s.logs.len(),
            )
        };

        let online_count = ports.iter().filter(|p| p.online).count();
        let admin_online = ports
            .iter()
            .find(|p| p.name == "Веб-админка")
            .map(|p| p.online)
            .unwrap_or(false);

        // Clean Left Sidebar (216px, Linear/Raycast style, no clunky borders)
        egui::SidePanel::left("sidebar")
            .resizable(false)
            .exact_width(216.0)
            .frame(
                egui::Frame::new()
                    .fill(BG_SIDEBAR)
                    .inner_margin(Margin::symmetric(14, 18))
                    .stroke(Stroke::new(1.0, BORDER_SUBTLE)),
            )
            .show(ctx, |ui| {
                // Brand header
                ui.horizontal(|ui| {
                    let (rect, _) = ui.allocate_exact_size(Vec2::splat(36.0), egui::Sense::hover());
                    ui.painter()
                        .rect_filled(rect, CornerRadius::same(11), ACCENT_SOFT);
                    ui.painter().rect_stroke(
                        rect,
                        CornerRadius::same(11),
                        Stroke::new(1.0, BORDER_ACTIVE),
                        egui::StrokeKind::Inside,
                    );
                    ui.painter().text(
                        rect.center(),
                        egui::Align2::CENTER_CENTER,
                        "M",
                        FontId::new(17.0, bold_family()),
                        ACCENT,
                    );
                    ui.add_space(6.0);
                    ui.vertical(|ui| {
                        ui.spacing_mut().item_spacing.y = 1.0;
                        ui.label(
                            RichText::new("mtpsrv")
                                .family(bold_family())
                                .size(16.0)
                                .color(TEXT_PRIMARY),
                        );
                        ui.label(
                            RichText::new("Layer 237 · Native")
                                .size(11.0)
                                .color(TEXT_DIM),
                        );
                    });
                });

                ui.add_space(22.0);
                ui.label(
                    RichText::new("НАВИГАЦИЯ")
                        .family(bold_family())
                        .size(10.0)
                        .color(TEXT_DIM),
                );
                ui.add_space(6.0);

                let nav_items = [
                    (Tab::Control, "Пульт", None),
                    (Tab::Logs, "Логи", Some(log_count)),
                    (Tab::Tests, "Тесты и подарки", None),
                    (Tab::Keys, "Ключи (.env)", None),
                    (Tab::Guide, "База знаний", None),
                ];

                for (tab, label, badge) in nav_items {
                    let active = self.tab == tab;
                    let resp = sidebar_nav_item(ui, label, badge, active);
                    if resp.clicked() {
                        self.tab = tab;
                    }
                    ui.add_space(3.0);
                }

                // Bottom pinned status summary + Open Admin CTA
                ui.with_layout(egui::Layout::bottom_up(egui::Align::LEFT), |ui| {
                    ui.add_space(4.0);
                    let open_btn = egui::Button::new(
                        RichText::new(if admin_online {
                            "Открыть админку"
                        } else {
                            "Админка (:2600)"
                        })
                        .family(bold_family())
                        .size(12.5)
                        .color(ACCENT_DARK),
                    )
                    .fill(ACCENT)
                    .corner_radius(CornerRadius::same(10))
                    .min_size(Vec2::new(ui.available_width(), 36.0));
                    if ui.add(open_btn).clicked() {
                        open_url(&admin_url);
                    }

                    ui.add_space(10.0);
                    egui::Frame::new()
                        .fill(BG_CARD)
                        .corner_radius(CornerRadius::same(12))
                        .inner_margin(Margin::symmetric(12, 10))
                        .stroke(Stroke::new(1.0, BORDER_SUBTLE))
                        .show(ui, |ui| {
                            ui.set_width(ui.available_width());
                            ui.horizontal(|ui| {
                                status_dot(
                                    ui,
                                    if online_count == ports.len() {
                                        STATUS_OK
                                    } else if online_count > 0 {
                                        STATUS_WARN
                                    } else {
                                        TEXT_DIM
                                    },
                                );
                                ui.label(
                                    RichText::new(format!(
                                        "{online_count} из {} онлайн",
                                        ports.len()
                                    ))
                                    .family(bold_family())
                                    .size(12.0)
                                    .color(TEXT_PRIMARY),
                                );
                            });
                            ui.add_space(4.0);
                            ui.label(
                                RichText::new(&mtproto_addr)
                                    .family(FontFamily::Monospace)
                                    .size(11.0)
                                    .color(TEXT_MUTED),
                            );
                        });
                });
            });

        // Main Workspace
        egui::CentralPanel::default()
            .frame(
                egui::Frame::new()
                    .fill(BG_CANVAS)
                    .inner_margin(Margin::symmetric(26, 22)),
            )
            .show(ctx, |ui| {
                // Minimal clean page header
                ui.horizontal(|ui| {
                    let (title, subtitle) = match self.tab {
                        Tab::Control => (
                            "Пульт управления",
                            format!("{}  ·  MTProto {}", self.root_dir.display(), mtproto_addr),
                        ),
                        Tab::Logs => (
                            "Живые логи",
                            "Поток вывода mtpsrv, админки, утилит и тестов".into(),
                        ),
                        Tab::Tests => (
                            "Тесты и подарки",
                            "Автотесты стека и импорт официальных 151 подарков".into(),
                        ),
                        Tab::Keys => (
                            "Ключи и пароль (.env)",
                            "Локальные секреты админки и API-токен".into(),
                        ),
                        Tab::Guide => (
                            "База знаний",
                            "Подключение клиентов, порты, метки Major/Hold и Bot API".into(),
                        ),
                    };
                    ui.vertical(|ui| {
                        ui.spacing_mut().item_spacing.y = 2.0;
                        ui.label(
                            RichText::new(title)
                                .family(bold_family())
                                .size(22.0)
                                .color(TEXT_PRIMARY),
                        );
                        ui.label(RichText::new(subtitle).size(12.0).color(TEXT_MUTED));
                    });
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        let (bg, fg, txt) = if admin_online {
                            (STATUS_OK_BG, STATUS_OK, "АДМИНКА ОНЛАЙН")
                        } else {
                            (STATUS_OFF_BG, TEXT_MUTED, "АДМИНКА OFFLINE")
                        };
                        pill_badge(ui, txt, bg, fg);
                    });
                });

                ui.add_space(18.0);

                match self.tab {
                    Tab::Control => {
                        self.ui_control(ui, &admin_url, &ports, &proc_mtp, &proc_adm)
                    }
                    Tab::Logs => self.ui_logs(ui),
                    Tab::Tests => self.ui_tests(ui),
                    Tab::Keys => self.ui_keys(ui),
                    Tab::Guide => self.ui_guide(ui, &mtproto_addr, &admin_url),
                }

                if let Some(msg) = toast {
                    egui::Area::new(egui::Id::new("toast"))
                        .anchor(egui::Align2::RIGHT_BOTTOM, Vec2::new(-22.0, -20.0))
                        .show(ctx, |ui| {
                            egui::Frame::new()
                                .fill(ACCENT_SOFT)
                                .corner_radius(CornerRadius::same(12))
                                .inner_margin(Margin::symmetric(16, 10))
                                .stroke(Stroke::new(1.0, BORDER_ACTIVE))
                                .show(ui, |ui| {
                                    ui.label(
                                        RichText::new(msg)
                                            .family(bold_family())
                                            .size(12.5)
                                            .color(ACCENT_TEXT),
                                    );
                                });
                        });
                }
            });
    }
}

impl MtpSrvApp {
    fn ui_control(
        &mut self,
        ui: &mut egui::Ui,
        admin_url: &str,
        ports: &[PortStatus],
        proc_mtp: &(Option<u32>, String),
        proc_adm: &(Option<u32>, String),
    ) {
        let mtp_status = process_status::classify(
            proc_mtp.0,
            ports.iter().any(|p| {
                p.online && matches!(p.name, "MTProto" | "Admin API" | "Bot API" | "Public Web")
            }),
        );
        let adm_status = process_status::classify(
            proc_adm.0,
            ports.iter().any(|p| p.online && p.name == "Веб-админка"),
        );

        egui::ScrollArea::vertical().show(ui, |ui| {
            // 1. Two clean service cards side-by-side
            ui.columns(2, |cols| {
                surface_card(&mut cols[0], |ui| {
                    ui.horizontal(|ui| {
                        ui.label(
                            RichText::new("MTProto Сервер")
                                .family(bold_family())
                                .size(15.5)
                                .color(TEXT_PRIMARY),
                        );
                        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                            process_status_chip(ui, mtp_status);
                        });
                    });
                    ui.add_space(4.0);
                    ui.label(
                        RichText::new("mtpsrv.exe  ·  :2398 / :2599 / :8081 / :2401")
                            .family(FontFamily::Monospace)
                            .size(11.5)
                            .color(TEXT_MUTED),
                    );
                    if !proc_mtp.1.is_empty() && mtp_status == process_status::Status::Offline {
                        ui.add_space(4.0);
                        ui.label(
                            RichText::new(format!("Выход: {}", proc_mtp.1))
                                .size(11.5)
                                .color(STATUS_ERR),
                        );
                    }
                    if mtp_status == process_status::Status::External {
                        ui.add_space(4.0);
                        ui.label(
                            RichText::new("Запущен вне пульта — управление из пульта заблокировано.")
                                .size(11.5)
                                .color(STATUS_WARN),
                        );
                    }
                    ui.add_space(12.0);
                    ui.horizontal_wrapped(|ui| {
                        ui.add_enabled_ui(mtp_status.can_start(), |ui| {
                            if primary_btn(ui, "Запустить").clicked() {
                                self.start_proc("mtpsrv");
                            }
                        });
                        ui.add_enabled_ui(mtp_status.can_control(), |ui| {
                            if soft_btn(ui, "Перезапустить").clicked() {
                                self.stop_proc("mtpsrv");
                                self.start_proc("mtpsrv");
                            }
                            if danger_btn(ui, "Стоп").clicked() {
                                self.stop_proc("mtpsrv");
                            }
                        });
                        if ghost_btn(ui, "Логи").clicked() {
                            self.tab = Tab::Logs;
                            self.log_stream = "mtpsrv".into();
                        }
                    });
                });

                surface_card(&mut cols[1], |ui| {
                    ui.horizontal(|ui| {
                        ui.label(
                            RichText::new("Веб-админка")
                                .family(bold_family())
                                .size(15.5)
                                .color(TEXT_PRIMARY),
                        );
                        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                            process_status_chip(ui, adm_status);
                        });
                    });
                    ui.add_space(4.0);
                    ui.label(
                        RichText::new(format!("mtpsrv-admin.exe  ·  {admin_url}"))
                            .family(FontFamily::Monospace)
                            .size(11.5)
                            .color(ACCENT),
                    );
                    if !proc_adm.1.is_empty() && adm_status == process_status::Status::Offline {
                        ui.add_space(4.0);
                        ui.label(
                            RichText::new(format!("Выход: {}", proc_adm.1))
                                .size(11.5)
                                .color(STATUS_ERR),
                        );
                    }
                    if adm_status == process_status::Status::External {
                        ui.add_space(4.0);
                        ui.label(
                            RichText::new("Запущена вне пульта — управление из пульта заблокировано.")
                                .size(11.5)
                                .color(STATUS_WARN),
                        );
                    }
                    ui.add_space(12.0);
                    ui.horizontal_wrapped(|ui| {
                        ui.add_enabled_ui(adm_status.can_start(), |ui| {
                            if primary_btn(ui, "Запустить").clicked() {
                                self.start_proc("mtpsrv-admin");
                            }
                        });
                        ui.add_enabled_ui(adm_status.can_control(), |ui| {
                            if soft_btn(ui, "Перезапустить").clicked() {
                                self.stop_proc("mtpsrv-admin");
                                self.start_proc("mtpsrv-admin");
                            }
                            if danger_btn(ui, "Стоп").clicked() {
                                self.stop_proc("mtpsrv-admin");
                            }
                        });
                        if ghost_btn(ui, "Логи").clicked() {
                            self.tab = Tab::Logs;
                            self.log_stream = "mtpsrv-admin".into();
                        }
                    });
                });
            });

            ui.add_space(14.0);

            // 2. Compact 2-column Bento Grid for all ports
            surface_card(ui, |ui| {
                ui.horizontal(|ui| {
                    ui.label(
                        RichText::new("Сетевые сервисы")
                            .family(bold_family())
                            .size(14.5)
                            .color(TEXT_PRIMARY),
                    );
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if ghost_btn(ui, "Пинг всех").clicked() {
                            self.run_task("probe_ports", Some("tests"));
                        }
                    });
                });
                ui.add_space(10.0);

                for pair in ports.chunks(2) {
                    ui.columns(2, |cols| {
                        for (i, p) in pair.iter().enumerate() {
                            port_tile(&mut cols[i], p);
                        }
                    });
                    ui.add_space(8.0);
                }
            });

            ui.add_space(14.0);

            // 3. Compact Infrastructure bar
            surface_card(ui, |ui| {
                let has_env = self.root_dir.join(".env").exists();
                ui.horizontal(|ui| {
                    ui.label(
                        RichText::new("Быстрые действия")
                            .family(bold_family())
                            .size(14.5)
                            .color(TEXT_PRIMARY),
                    );
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if has_env {
                            pill_badge(ui, ".env ГОТОВ", STATUS_OK_BG, STATUS_OK);
                        } else {
                            pill_badge(ui, ".env НЕ СОЗДАН", STATUS_ERR_BG, STATUS_ERR);
                        }
                    });
                });
                ui.add_space(10.0);
                ui.horizontal_wrapped(|ui| {
                    if soft_btn(ui, "Postgres :15432").clicked() {
                        self.run_task("pg_local_start", Some("tools"));
                    }
                    if soft_btn(ui, "Docker БД ↑").clicked() {
                        self.run_task("docker_up", Some("tools"));
                    }
                    if ghost_btn(ui, "Docker БД ↓").clicked() {
                        self.run_task("docker_down", Some("tools"));
                    }
                    if ghost_btn(ui, "Создать .env").clicked() {
                        self.run_task("init_env", None);
                    }
                    if ghost_btn(ui, "Метки Major/Hold").clicked() {
                        self.run_task("list_badges", Some("tools"));
                    }
                });
            });
        });
    }

    fn ui_keys(&mut self, ui: &mut egui::Ui) {
        egui::ScrollArea::vertical().show(ui, |ui| {
            surface_card(ui, |ui| {
                ui.horizontal(|ui| {
                    ui.label(
                        RichText::new("Секреты в .env")
                            .family(bold_family())
                            .size(15.5)
                            .color(TEXT_PRIMARY),
                    );
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if ghost_btn(
                            ui,
                            if self.show_secrets {
                                "Скрыть значения"
                            } else {
                                "Показать значения"
                            },
                        )
                        .clicked()
                        {
                            self.show_secrets = !self.show_secrets;
                        }
                    });
                });
                ui.add_space(4.0);
                ui.label(
                    RichText::new(
                        "После сохранения перезапустите mtpsrv-admin, чтобы применить новый пароль.",
                    )
                    .size(12.0)
                    .color(TEXT_MUTED),
                );
                ui.add_space(14.0);

                egui::Grid::new("env_creds_grid")
                    .num_columns(3)
                    .spacing([12.0, 12.0])
                    .show(ui, |ui| {
                        ui.label(
                            RichText::new("Пароль админки")
                                .family(bold_family())
                                .size(12.5)
                                .color(TEXT_MUTED),
                        );
                        ui.add(
                            egui::TextEdit::singleline(&mut self.env_admin_pass)
                                .password(!self.show_secrets)
                                .font(FontId::monospace(12.5))
                                .desired_width(360.0),
                        );
                        ui.horizontal(|ui| {
                            if ghost_btn(ui, "Копировать").clicked() {
                                ui.ctx().copy_text(self.env_admin_pass.clone());
                                if let Ok(mut s) = self.state.lock() {
                                    s.set_toast("Пароль админки скопирован");
                                }
                            }
                            if soft_btn(ui, "Новый").clicked() {
                                self.env_admin_pass = generate_random_password();
                            }
                        });
                        ui.end_row();

                        ui.label(
                            RichText::new("SESSION_KEY")
                                .family(bold_family())
                                .size(12.5)
                                .color(TEXT_MUTED),
                        );
                        ui.add(
                            egui::TextEdit::singleline(&mut self.env_session_key)
                                .password(!self.show_secrets)
                                .font(FontId::monospace(12.5))
                                .desired_width(360.0),
                        );
                        ui.horizontal(|ui| {
                            if ghost_btn(ui, "Копировать").clicked() {
                                ui.ctx().copy_text(self.env_session_key.clone());
                                if let Ok(mut s) = self.state.lock() {
                                    s.set_toast("Сессионный ключ скопирован");
                                }
                            }
                            if soft_btn(ui, "Новый").clicked() {
                                self.env_session_key = generate_hex_key();
                            }
                        });
                        ui.end_row();

                        ui.label(
                            RichText::new("Admin API Token")
                                .family(bold_family())
                                .size(12.5)
                                .color(TEXT_MUTED),
                        );
                        ui.add(
                            egui::TextEdit::singleline(&mut self.env_api_token)
                                .password(!self.show_secrets)
                                .font(FontId::monospace(12.5))
                                .desired_width(360.0),
                        );
                        ui.horizontal(|ui| {
                            if ghost_btn(ui, "Копировать").clicked() {
                                ui.ctx().copy_text(self.env_api_token.clone());
                                if let Ok(mut s) = self.state.lock() {
                                    s.set_toast("Admin API токен скопирован");
                                }
                            }
                            if soft_btn(ui, "Новый").clicked() {
                                self.env_api_token = generate_hex_key();
                            }
                        });
                        ui.end_row();
                    });

                ui.add_space(16.0);
                ui.horizontal(|ui| {
                    if primary_btn(ui, "Сохранить в .env").clicked() {
                        match save_env_updates(
                            &self.root_dir.join(".env"),
                            &[
                                ("TELESRV_ADMIN_UI_PASSWORD", &self.env_admin_pass),
                                ("TELESRV_ADMIN_SESSION_KEY", &self.env_session_key),
                                ("TELESRV_ADMIN_API_TOKEN", &self.env_api_token),
                            ],
                        ) {
                            Ok(()) => {
                                if let Ok(mut s) = self.state.lock() {
                                    s.push_log(
                                        "tools",
                                        LogLevel::Ok,
                                        "Ключи и пароль админки сохранены в .env".into(),
                                    );
                                    s.set_toast("Сохранено в .env");
                                }
                            }
                            Err(e) => {
                                if let Ok(mut s) = self.state.lock() {
                                    s.push_log(
                                        "tools",
                                        LogLevel::Err,
                                        format!("Ошибка записи .env: {e}"),
                                    );
                                    s.set_toast("Ошибка записи .env");
                                }
                            }
                        }
                    }
                    if ghost_btn(ui, "Перечитать .env").clicked() {
                        let m = parse_dot_env(&self.root_dir.join(".env"));
                        self.env_admin_pass = m
                            .get("TELESRV_ADMIN_UI_PASSWORD")
                            .cloned()
                            .unwrap_or_default();
                        self.env_session_key = m
                            .get("TELESRV_ADMIN_SESSION_KEY")
                            .cloned()
                            .unwrap_or_default();
                        self.env_api_token = m
                            .get("TELESRV_ADMIN_API_TOKEN")
                            .cloned()
                            .unwrap_or_default();
                        if let Ok(mut s) = self.state.lock() {
                            s.set_toast("Загружено из .env");
                        }
                    }
                });
            });
        });
    }

    fn ui_logs(&mut self, ui: &mut egui::Ui) {
        surface_card(ui, |ui| {
            ui.horizontal_wrapped(|ui| {
                for (key, label) in [
                    ("all", "Все"),
                    ("mtpsrv", "mtpsrv"),
                    ("mtpsrv-admin", "admin"),
                    ("tools", "Утилиты"),
                    ("tests", "Тесты"),
                ] {
                    let active = self.log_stream == key;
                    let btn = egui::Button::new(
                        RichText::new(label)
                            .family(bold_family())
                            .size(12.0)
                            .color(if active { ACCENT_TEXT } else { TEXT_MUTED }),
                    )
                    .fill(if active { ACCENT_SOFT } else { BG_INPUT })
                    .corner_radius(CornerRadius::same(10))
                    .min_size(Vec2::new(56.0, 30.0));
                    if ui.add(btn).clicked() {
                        self.log_stream = key.into();
                    }
                }
                ui.add_space(6.0);
                ui.add(
                    egui::TextEdit::singleline(&mut self.log_filter)
                        .hint_text("Поиск по логам...")
                        .desired_width(190.0),
                );
                if ghost_btn(
                    ui,
                    if self.auto_scroll {
                        "Автоскролл: ВКЛ"
                    } else {
                        "Автоскролл: ВЫКЛ"
                    },
                )
                .clicked()
                {
                    self.auto_scroll = !self.auto_scroll;
                }
                if danger_btn(ui, "Очистить").clicked() {
                    let mut s = self.state.lock().unwrap();
                    if self.log_stream == "all" {
                        s.logs.clear();
                    } else {
                        s.logs.retain(|l| l.stream != self.log_stream);
                    }
                }
            });
        });

        ui.add_space(10.0);

        let lines: Vec<LogLine> = {
            let s = self.state.lock().unwrap();
            let q = self.log_filter.trim().to_lowercase();
            s.logs
                .iter()
                .filter(|l| self.log_stream == "all" || l.stream == self.log_stream)
                .filter(|l| {
                    q.is_empty()
                        || l.text.to_lowercase().contains(&q)
                        || l.stream.to_lowercase().contains(&q)
                })
                .cloned()
                .collect()
        };

        egui::Frame::new()
            .fill(BG_TERMINAL)
            .corner_radius(CornerRadius::same(14))
            .inner_margin(Margin::same(14))
            .stroke(Stroke::new(1.0, BORDER_SUBTLE))
            .show(ui, |ui| {
                egui::ScrollArea::vertical()
                    .stick_to_bottom(self.auto_scroll)
                    .auto_shrink([false, false])
                    .show(ui, |ui| {
                        if lines.is_empty() {
                            ui.label(
                                RichText::new("Логов пока нет. Запусти сервер, админку или тест.")
                                    .size(12.5)
                                    .color(TEXT_DIM),
                            );
                        } else {
                            for l in &lines {
                                let color = match l.level {
                                    LogLevel::Ok => STATUS_OK,
                                    LogLevel::Err => STATUS_ERR,
                                    LogLevel::Warn => STATUS_WARN,
                                    LogLevel::Info => ACCENT,
                                    LogLevel::Out => TEXT_PRIMARY,
                                };
                                ui.label(
                                    RichText::new(format!("[{}] {}", l.stream, l.text))
                                        .family(FontFamily::Monospace)
                                        .size(12.0)
                                        .color(color),
                                );
                            }
                        }
                    });
            });
    }

    fn ui_tests(&mut self, ui: &mut egui::Ui) {
        egui::ScrollArea::vertical().show(ui, |ui| {
            surface_card(ui, |ui| {
                ui.label(
                    RichText::new("Автотесты и диагностика")
                        .family(bold_family())
                        .size(15.5)
                        .color(TEXT_PRIMARY),
                );
                ui.add_space(4.0);
                ui.label(
                    RichText::new("Вывод сразу перенаправляется во вкладку «Логи».")
                        .size(12.0)
                        .color(TEXT_MUTED),
                );
                ui.add_space(12.0);
                ui.horizontal_wrapped(|ui| {
                    if primary_btn(ui, "Пинг всех портов").clicked() {
                        self.run_task("probe_ports", Some("tests"));
                    }
                    if soft_btn(ui, "Bot API (190+)").clicked() {
                        self.run_task("test_botapi", Some("tests"));
                    }
                    if soft_btn(ui, "Метки Major / Hold").clicked() {
                        self.run_task("test_badges", Some("tests"));
                    }
                    if soft_btn(ui, "giftfetch").clicked() {
                        self.run_task("test_giftfetch", Some("tests"));
                    }
                    if soft_btn(ui, "Star Gifts RPC").clicked() {
                        self.run_task("test_stargifts", Some("tests"));
                    }
                    if soft_btn(ui, "Admin backend").clicked() {
                        self.run_task("test_admin", Some("tests"));
                    }
                });
            });

            ui.add_space(14.0);

            surface_card(ui, |ui| {
                let has_gifts = self
                    .root_dir
                    .join("data\\official-gifts\\manifest.json")
                    .exists();
                ui.horizontal(|ui| {
                    ui.label(
                        RichText::new("Импорт официальных подарков (151 шт., 124 NFT)")
                            .family(bold_family())
                            .size(15.5)
                            .color(TEXT_PRIMARY),
                    );
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if has_gifts {
                            pill_badge(ui, "СНАПШОТ ГОТОВ", ACCENT_SOFT, ACCENT_TEXT);
                        } else {
                            pill_badge(ui, "НЕТ СНАПШОТА", STATUS_ERR_BG, STATUS_ERR);
                        }
                    });
                });
                ui.add_space(4.0);
                ui.label(
                    RichText::new(
                        "Перед импортом запусти mtpsrv.exe и проверь Admin API Token во вкладке «Ключи».",
                    )
                    .size(12.0)
                    .color(TEXT_MUTED),
                );
                ui.add_space(12.0);
                ui.horizontal_wrapped(|ui| {
                    if primary_btn(ui, "Импортировать все 151 (с NFT)").clicked() {
                        self.run_task("giftimport_all", Some("tools"));
                    }
                    if soft_btn(ui, "Импорт 11 обычных").clicked() {
                        self.run_task("giftimport_regular", Some("tools"));
                    }
                    if ghost_btn(ui, "Пробный прогон (Dry Run)").clicked() {
                        self.run_task("giftimport_dry", Some("tools"));
                    }
                });
            });
        });
    }

    fn ui_guide(&mut self, ui: &mut egui::Ui, mtproto_addr: &str, admin_url: &str) {
        struct KbArticle<'a> {
            category: &'a str,
            title: &'a str,
            summary: &'a str,
            bullets: &'a [&'a str],
            command: Option<&'a str>,
        }

        let mtp_line = format!("MTProto-порт для клиентов: {mtproto_addr} (TCP и WebSocket).");
        let adm_line = format!(
            "Веб-админка: {admin_url} (логин: admin, пароль/ключи — во вкладке «Ключи»)."
        );

        let articles = [
            KbArticle {
                category: "Архитектура",
                title: "Что такое mtpsrv",
                summary: "Независимый self-hosted Telegram MTProto-сервер (Go 1.26, TL Layer 237, системный аккаунт @mtpsrv).",
                bullets: &[
                    &mtp_line,
                    &adm_line,
                    "Admin API :2599 · Bot API (190+ методов) :8081 · Public Web :2401.",
                    "БД: локальный PostgreSQL 17 (:15432) + Redis (:6399).",
                ],
                command: None,
            },
            KbArticle {
                category: "Подключение",
                title: "Подключение клиента Telegram",
                summary: "Укажите адрес сервера и публичный RSA-ключ в сборке Telegram Desktop / OwpenGram / Kotatogram.",
                bullets: &[
                    "MTProto адрес по умолчанию: 127.0.0.1:2398 (DC 2).",
                    "Публичный RSA-ключ: data\\server_rsa.pub.pem.",
                    "Dev-код входа: 12345. Служебные уведомления приходят от @mtpsrv (777000).",
                ],
                command: None,
            },
            KbArticle {
                category: "Метки",
                title: "Адаптивные метки Major, Hold и кастомные SVG/TGS",
                summary: "Прозрачные векторные розетки (text_color=true) автоматически подстраиваются под NFT-фон профиля.",
                bullets: &[
                    "Major и Hold выдаются в 1 клик в админке → Верификация (авто-боты привязаны).",
                    "В админке можно загрузить собственный SVG или .tgs — сервер сам создаст верификатора.",
                ],
                command: Some(r".\bin\mtpsrv-verifymark.exe -list-badges"),
            },
            KbArticle {
                category: "Подарки",
                title: "151 официальный подарок и NFT-коллекции",
                summary: "Импорт из data\\official-gifts доступен на вкладке «Тесты и подарки» или в веб-админке.",
                bullets: &[
                    "Поддержка Shift-выбора, реальных фонов, редкостей, апгрейдов, офферов и аукционов.",
                    "Вывод звёзд с каналов работает без 24-часового/7-дневного ожидания в локальном режиме.",
                ],
                command: Some(r".\scripts\import-all-gifts.ps1"),
            },
            KbArticle {
                category: "Bot API",
                title: "Локальный Bot API (:8081)",
                summary: "Совместим с aiogram, python-telegram-bot, grammY и telethon.",
                bullets: &[
                    "Базовый URL: http://127.0.0.1:8081/bot<TOKEN>/<method>.",
                    "Поддерживаются verifyUser, verifyChat, подарки, инвайты, стикерпаки, рассылки.",
                ],
                command: Some("http://127.0.0.1:8081"),
            },
        ];

        surface_card(ui, |ui| {
            ui.horizontal_wrapped(|ui| {
                ui.add(
                    egui::TextEdit::singleline(&mut self.kb_query)
                        .hint_text("Поиск по базе знаний...")
                        .desired_width(280.0),
                );
                if !self.kb_query.is_empty() && ghost_btn(ui, "Сброс").clicked() {
                    self.kb_query.clear();
                }
                ui.add_space(6.0);
                for cat in ["Все", "Архитектура", "Подключение", "Метки", "Подарки", "Bot API"]
                {
                    let active = self.kb_category == cat;
                    let btn = egui::Button::new(
                        RichText::new(cat)
                            .family(bold_family())
                            .size(11.5)
                            .color(if active { ACCENT_TEXT } else { TEXT_MUTED }),
                    )
                    .fill(if active { ACCENT_SOFT } else { BG_INPUT })
                    .corner_radius(CornerRadius::same(10))
                    .min_size(Vec2::new(0.0, 28.0));
                    if ui.add(btn).clicked() {
                        self.kb_category = cat.to_string();
                    }
                }
            });
        });

        ui.add_space(12.0);

        let q = self.kb_query.trim().to_lowercase();
        egui::ScrollArea::vertical().show(ui, |ui| {
            let mut shown = 0usize;
            for art in &articles {
                if self.kb_category != "Все" && art.category != self.kb_category {
                    continue;
                }
                if !q.is_empty() {
                    let hay = format!(
                        "{} {} {} {} {}",
                        art.category,
                        art.title,
                        art.summary,
                        art.bullets.join(" "),
                        art.command.unwrap_or("")
                    )
                    .to_lowercase();
                    if !hay.contains(&q) {
                        continue;
                    }
                }
                shown += 1;
                surface_card(ui, |ui| {
                    ui.horizontal(|ui| {
                        ui.label(
                            RichText::new(art.title)
                                .family(bold_family())
                                .size(15.0)
                                .color(TEXT_PRIMARY),
                        );
                        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                            pill_badge(ui, art.category, ACCENT_SOFT, ACCENT_TEXT);
                        });
                    });
                    ui.add_space(4.0);
                    ui.label(RichText::new(art.summary).size(12.5).color(TEXT_MUTED));
                    ui.add_space(6.0);
                    for b in art.bullets {
                        ui.label(RichText::new(format!("• {b}")).size(12.0).color(TEXT_PRIMARY));
                    }
                    if let Some(cmd) = art.command {
                        ui.add_space(8.0);
                        egui::Frame::new()
                            .fill(BG_TERMINAL)
                            .corner_radius(CornerRadius::same(10))
                            .inner_margin(Margin::symmetric(12, 8))
                            .stroke(Stroke::new(1.0, BORDER_SUBTLE))
                            .show(ui, |ui| {
                                ui.horizontal(|ui| {
                                    ui.label(
                                        RichText::new(cmd)
                                            .family(FontFamily::Monospace)
                                            .size(12.0)
                                            .color(ACCENT),
                                    );
                                    ui.with_layout(
                                        egui::Layout::right_to_left(egui::Align::Center),
                                        |ui| {
                                            if ghost_btn(ui, "Копировать").clicked() {
                                                ui.ctx().copy_text(cmd.to_string());
                                                if let Ok(mut s) = self.state.lock() {
                                                    s.set_toast("Скопировано");
                                                }
                                            }
                                        },
                                    );
                                });
                            });
                    }
                });
                ui.add_space(10.0);
            }
            if shown == 0 {
                surface_card(ui, |ui| {
                    ui.label(
                        RichText::new("По этому запросу ничего не найдено.")
                            .size(12.5)
                            .color(TEXT_MUTED),
                    );
                });
            }
        });
    }
}

// --- Clean UI Components ---

fn sidebar_nav_item(
    ui: &mut egui::Ui,
    label: &str,
    badge: Option<usize>,
    active: bool,
) -> egui::Response {
    let desired = Vec2::new(ui.available_width(), 36.0);
    let (rect, resp) = ui.allocate_exact_size(desired, egui::Sense::click());
    let hovered = resp.hovered();

    let fill = if active {
        ACCENT_SOFT
    } else if hovered {
        BG_CARD_ALT
    } else {
        Color32::TRANSPARENT
    };
    if fill != Color32::TRANSPARENT {
        ui.painter().rect_filled(rect, CornerRadius::same(10), fill);
    }
    if active {
        let bar = egui::Rect::from_min_size(
            Pos2::new(rect.left() + 4.0, rect.center().y - 8.0),
            Vec2::new(3.0, 16.0),
        );
        ui.painter()
            .rect_filled(bar, CornerRadius::same(2), ACCENT);
    }

    let text_color = if active {
        ACCENT_TEXT
    } else if hovered {
        TEXT_PRIMARY
    } else {
        TEXT_MUTED
    };
    ui.painter().text(
        Pos2::new(rect.left() + 14.0, rect.center().y),
        egui::Align2::LEFT_CENTER,
        label,
        FontId::new(13.0, if active { bold_family() } else { FontFamily::Proportional }),
        text_color,
    );

    if let Some(count) = badge {
        if count > 0 {
            ui.painter().text(
                Pos2::new(rect.right() - 12.0, rect.center().y),
                egui::Align2::RIGHT_CENTER,
                format!("{count}"),
                FontId::new(11.0, FontFamily::Monospace),
                if active { ACCENT } else { TEXT_DIM },
            );
        }
    }
    resp
}

fn port_tile(ui: &mut egui::Ui, p: &PortStatus) {
    egui::Frame::new()
        .fill(BG_CARD_ALT)
        .corner_radius(CornerRadius::same(12))
        .inner_margin(Margin::symmetric(12, 10))
        .stroke(Stroke::new(1.0, BORDER_SUBTLE))
        .show(ui, |ui| {
            ui.set_width(ui.available_width());
            ui.horizontal(|ui| {
                status_dot(ui, if p.online { STATUS_OK } else { TEXT_DIM });
                ui.vertical(|ui| {
                    ui.spacing_mut().item_spacing.y = 1.0;
                    ui.label(
                        RichText::new(p.name)
                            .family(bold_family())
                            .size(13.0)
                            .color(TEXT_PRIMARY),
                    );
                    let meta = if p.online {
                        format!("{}  ·  {} ms", p.addr, p.latency_ms)
                    } else {
                        format!("{}  ·  {}", p.addr, p.desc)
                    };
                    ui.label(
                        RichText::new(meta)
                            .family(FontFamily::Monospace)
                            .size(11.0)
                            .color(TEXT_MUTED),
                    );
                });
                ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                    if let Some(u) = &p.url {
                        if mini_btn(ui, "Открыть").clicked() {
                            open_url(u);
                        }
                    } else {
                        ui.label(
                            RichText::new(if p.online { "ON" } else { "OFF" })
                                .family(bold_family())
                                .size(10.5)
                                .color(if p.online { STATUS_OK } else { TEXT_DIM }),
                        );
                    }
                });
            });
        });
}

fn status_dot(ui: &mut egui::Ui, color: Color32) {
    let (rect, _) = ui.allocate_exact_size(Vec2::splat(10.0), egui::Sense::hover());
    ui.painter().circle_filled(rect.center(), 4.0, color);
}

fn process_status_chip(ui: &mut egui::Ui, status: process_status::Status) {
    use process_status::Status;
    match status {
        Status::Managed(pid, true) => {
            pill_badge(ui, &format!("ONLINE · PID {pid}"), STATUS_OK_BG, STATUS_OK)
        }
        Status::Managed(pid, false) => {
            pill_badge(ui, &format!("PID {pid} · СТАРТ"), STATUS_WARN_BG, STATUS_WARN)
        }
        Status::External => pill_badge(ui, "ONLINE · ВНЕ ПУЛЬТА", STATUS_OK_BG, STATUS_OK),
        Status::Offline => pill_badge(ui, "ОСТАНОВЛЕН", STATUS_OFF_BG, TEXT_MUTED),
    }
}

fn surface_card(ui: &mut egui::Ui, add_contents: impl FnOnce(&mut egui::Ui)) {
    egui::Frame::new()
        .fill(BG_CARD)
        .corner_radius(CornerRadius::same(16))
        .inner_margin(Margin::same(16))
        .stroke(Stroke::new(1.0, BORDER_SUBTLE))
        .show(ui, |ui| {
            ui.set_width(ui.available_width());
            add_contents(ui);
        });
}

fn primary_btn(ui: &mut egui::Ui, label: &str) -> egui::Response {
    ui.add(
        egui::Button::new(
            RichText::new(label)
                .family(bold_family())
                .size(12.5)
                .color(ACCENT_DARK),
        )
        .fill(ACCENT)
        .corner_radius(CornerRadius::same(10))
        .min_size(Vec2::new(0.0, 32.0)),
    )
}

fn soft_btn(ui: &mut egui::Ui, label: &str) -> egui::Response {
    ui.add(
        egui::Button::new(
            RichText::new(label)
                .family(bold_family())
                .size(12.5)
                .color(ACCENT_TEXT),
        )
        .fill(ACCENT_SOFT)
        .corner_radius(CornerRadius::same(10))
        .min_size(Vec2::new(0.0, 32.0)),
    )
}

fn ghost_btn(ui: &mut egui::Ui, label: &str) -> egui::Response {
    ui.add(
        egui::Button::new(RichText::new(label).size(12.5).color(TEXT_PRIMARY))
            .fill(BG_CARD_ALT)
            .stroke(Stroke::new(1.0, BORDER_SUBTLE))
            .corner_radius(CornerRadius::same(10))
            .min_size(Vec2::new(0.0, 32.0)),
    )
}

fn mini_btn(ui: &mut egui::Ui, label: &str) -> egui::Response {
    ui.add(
        egui::Button::new(RichText::new(label).size(11.0).color(ACCENT))
            .fill(BG_INPUT)
            .stroke(Stroke::new(1.0, BORDER_SUBTLE))
            .corner_radius(CornerRadius::same(8))
            .min_size(Vec2::new(0.0, 24.0)),
    )
}

fn danger_btn(ui: &mut egui::Ui, label: &str) -> egui::Response {
    ui.add(
        egui::Button::new(
            RichText::new(label)
                .family(bold_family())
                .size(12.5)
                .color(STATUS_ERR),
        )
        .fill(STATUS_ERR_BG)
        .corner_radius(CornerRadius::same(10))
        .min_size(Vec2::new(0.0, 32.0)),
    )
}

fn pill_badge(ui: &mut egui::Ui, text: &str, fill: Color32, fg: Color32) {
    egui::Frame::new()
        .fill(fill)
        .corner_radius(CornerRadius::same(99))
        .inner_margin(Margin::symmetric(10, 4))
        .show(ui, |ui| {
            ui.label(
                RichText::new(text)
                    .family(bold_family())
                    .size(10.5)
                    .color(fg),
            );
        });
}

// --- Typography & Theme ---

fn setup_fonts(ctx: &egui::Context) {
    let mut fonts = FontDefinitions::default();
    if let Ok(bytes) = std::fs::read(r"C:\Windows\Fonts\segoeui.ttf") {
        fonts
            .font_data
            .insert("segoe_reg".into(), Arc::new(FontData::from_owned(bytes)));
        fonts
            .families
            .entry(FontFamily::Proportional)
            .or_default()
            .insert(0, "segoe_reg".into());
    }
    if let Ok(bytes) = std::fs::read(r"C:\Windows\Fonts\segoeuib.ttf") {
        fonts
            .font_data
            .insert("segoe_bold".into(), Arc::new(FontData::from_owned(bytes)));
        let bold_list = fonts.families.entry(bold_family()).or_default();
        bold_list.insert(0, "segoe_bold".into());
    } else {
        let fallback = fonts
            .families
            .get(&FontFamily::Proportional)
            .cloned()
            .unwrap_or_default();
        fonts.families.insert(bold_family(), fallback);
    }
    if let Ok(bytes) = std::fs::read(r"C:\Windows\Fonts\consola.ttf") {
        fonts
            .font_data
            .insert("consola_reg".into(), Arc::new(FontData::from_owned(bytes)));
        fonts
            .families
            .entry(FontFamily::Monospace)
            .or_default()
            .insert(0, "consola_reg".into());
    }
    ctx.set_fonts(fonts);
}

fn setup_theme(ctx: &egui::Context) {
    let mut style = (*ctx.style()).clone();
    style.spacing.item_spacing = Vec2::new(8.0, 8.0);
    style.spacing.button_padding = Vec2::new(12.0, 6.0);
    ctx.set_style(style);

    let mut v = egui::Visuals::dark();
    v.window_fill = BG_CANVAS;
    v.panel_fill = BG_CANVAS;
    v.extreme_bg_color = BG_INPUT;
    v.faint_bg_color = BG_SIDEBAR;
    v.selection.bg_fill = ACCENT_SOFT;
    v.selection.stroke = Stroke::new(1.0, ACCENT);
    v.widgets.noninteractive.bg_fill = BG_CARD;
    v.widgets.noninteractive.fg_stroke = Stroke::new(1.0, TEXT_PRIMARY);
    v.widgets.noninteractive.bg_stroke = Stroke::new(1.0, BORDER_SUBTLE);
    v.widgets.inactive.bg_fill = BG_INPUT;
    v.widgets.inactive.fg_stroke = Stroke::new(1.0, TEXT_PRIMARY);
    v.widgets.inactive.bg_stroke = Stroke::new(1.0, BORDER_SUBTLE);
    v.widgets.inactive.corner_radius = CornerRadius::same(10);
    v.widgets.hovered.bg_fill = BG_CARD_ALT;
    v.widgets.hovered.fg_stroke = Stroke::new(1.0, ACCENT_TEXT);
    v.widgets.hovered.bg_stroke = Stroke::new(1.0, BORDER_ACTIVE);
    v.widgets.hovered.corner_radius = CornerRadius::same(10);
    v.widgets.active.bg_fill = ACCENT_SOFT;
    v.widgets.active.fg_stroke = Stroke::new(1.0, ACCENT_TEXT);
    v.widgets.active.bg_stroke = Stroke::new(1.0, ACCENT);
    v.widgets.active.corner_radius = CornerRadius::same(10);
    ctx.set_visuals(v);
}

// --- Process / Env / Network helpers ---

fn spawn_log_reader<R: std::io::Read + Send + 'static>(
    state: Arc<Mutex<SharedState>>,
    stream: String,
    r: R,
    is_err: bool,
) {
    let _ = spawn_log_reader_join(state, stream, r, is_err);
}

fn spawn_log_reader_join<R: std::io::Read + Send + 'static>(
    state: Arc<Mutex<SharedState>>,
    stream: String,
    r: R,
    is_err: bool,
) -> thread::JoinHandle<()> {
    thread::spawn(move || {
        let reader = BufReader::new(r);
        for line in reader.lines().map_while(Result::ok) {
            let low = line.to_lowercase();
            let lvl = if low.contains("\terror\t") || low.contains("\tfatal\t") || low.contains("fail:") {
                LogLevel::Err
            } else if low.contains("\twarn\t") {
                LogLevel::Warn
            } else if low.contains("pass")
                || low.contains("ready")
                || low.contains("listening")
                || low.starts_with("ok")
            {
                LogLevel::Ok
            } else if is_err {
                LogLevel::Out
            } else {
                LogLevel::Out
            };
            if let Ok(mut s) = state.lock() {
                s.push_log(&stream, lvl, line);
            }
        }
    })
}

fn resolve_root_dir() -> PathBuf {
    if let Ok(exe) = std::env::current_exe() {
        if let Some(dir) = exe.parent() {
            if dir
                .file_name()
                .map(|n| n.eq_ignore_ascii_case("bin"))
                .unwrap_or(false)
            {
                if let Some(parent) = dir.parent() {
                    return parent.to_path_buf();
                }
            }
            if dir.join("bin").exists() || dir.join("data").exists() {
                return dir.to_path_buf();
            }
        }
    }
    std::env::current_dir().unwrap_or_else(|_| PathBuf::from("."))
}

fn parse_dot_env(path: &Path) -> HashMap<String, String> {
    let mut map = HashMap::new();
    let Ok(raw) = std::fs::read_to_string(path) else {
        return map;
    };
    for line in raw.lines() {
        let t = line.trim();
        if t.is_empty() || t.starts_with('#') {
            continue;
        }
        if let Some((k, v)) = t.split_once('=') {
            let val = v.trim().trim_matches('"').trim_matches('\'').to_string();
            map.insert(k.trim().to_string(), val);
        }
    }
    map
}

fn save_env_updates(path: &Path, pairs: &[(&str, &str)]) -> std::io::Result<()> {
    let existing = std::fs::read_to_string(path).unwrap_or_default();
    let mut seen = HashMap::new();
    let mut out = Vec::new();
    for line in existing.lines() {
        let trimmed = line.trim();
        let mut replaced = false;
        if !trimmed.is_empty() && !trimmed.starts_with('#') {
            if let Some((k, _)) = trimmed.split_once('=') {
                let key = k.trim();
                for &(uk, uv) in pairs {
                    if key == uk {
                        out.push(format!("{uk}={uv}"));
                        seen.insert(uk, true);
                        replaced = true;
                        break;
                    }
                }
            }
        }
        if !replaced {
            out.push(line.to_string());
        }
    }
    for &(uk, uv) in pairs {
        if !seen.contains_key(uk) {
            out.push(format!("{uk}={uv}"));
        }
    }
    std::fs::write(path, out.join("\n") + "\n")
}

fn generate_random_password() -> String {
    const ALPHABET: &[u8] = b"ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789";
    let hex = generate_hex_key();
    let bytes = hex.as_bytes();
    let mut out = String::with_capacity(20);
    for i in 0..20 {
        let a = bytes[(i * 2) % bytes.len()] as usize;
        let b = bytes[(i * 2 + 1) % bytes.len()] as usize;
        let idx = (a * 31 + b + i * 17) % ALPHABET.len();
        out.push(ALPHABET[idx] as char);
    }
    out
}

fn generate_hex_key() -> String {
    use std::collections::hash_map::RandomState;
    use std::hash::{BuildHasher, Hasher};
    let mut out = String::with_capacity(64);
    for i in 0..4u64 {
        let mut h = RandomState::new().build_hasher();
        h.write_u64(i);
        h.write_u128(
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap_or_default()
                .as_nanos(),
        );
        out.push_str(&format!("{:016x}", h.finish()));
    }
    out
}

fn apply_env(cmd: &mut Command, root: &Path) {
    for (k, v) in parse_dot_env(&root.join(".env")) {
        if std::env::var_os(&k).is_none() {
            cmd.env(k, v);
        }
    }
}

fn resolve_addresses(root: &Path) -> (String, String, String, String, String) {
    let env = parse_dot_env(&root.join(".env"));
    let pick = |key: &str, fallback: &str| -> String {
        let inherited = std::env::var(key).ok();
        let v = inherited
            .as_deref()
            .or_else(|| env.get(key).map(String::as_str))
            .unwrap_or("")
            .trim();
        if v.is_empty() {
            fallback.to_string()
        } else if v.starts_with(':') {
            format!("127.0.0.1{v}")
        } else if let Some(rest) = v.strip_prefix("0.0.0.0:") {
            format!("127.0.0.1:{rest}")
        } else {
            v.to_string()
        }
    };
    (
        pick("TELESRV_MTPROTO_ADDR", "127.0.0.1:2398"),
        pick("TELESRV_ADMIN_UI_ADDR", "127.0.0.1:2600"),
        pick("TELESRV_ADMIN_API_ADDR", "127.0.0.1:2599"),
        pick("TELESRV_BOT_API_ADDR", "127.0.0.1:8081"),
        pick("TELESRV_PUBLIC_HTTP_ADDR", "127.0.0.1:2401"),
    )
}

fn resolve_redis(root: &Path) -> (String, String) {
    let file = parse_dot_env(&root.join(".env"));
    let process_addr = std::env::var("TELESRV_REDIS_ADDR").ok();
    let addr = redis_dep::configured_addr(
        process_addr.as_deref(),
        file.get("TELESRV_REDIS_ADDR").map(String::as_str),
    );
    let password = std::env::var("TELESRV_REDIS_PASSWORD")
        .ok()
        .or_else(|| file.get("TELESRV_REDIS_PASSWORD").cloned())
        .unwrap_or_default();
    (addr, password)
}

#[cfg(windows)]
fn try_start_local_redis(addr: &str, password: &str) {
    if !redis_dep::is_native_dev_service(addr) {
        return;
    }
    let mut cmd = Command::new("sc.exe");
    cmd.args(["start", "Memurai"])
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null());
    hide_window(&mut cmd);
    let mut helper = cmd.spawn().ok();
    let deadline = Instant::now() + Duration::from_secs(5);
    while Instant::now() < deadline {
        if redis_dep::ping(addr, password).0 {
            break;
        }
        if let Some(child) = helper.as_mut() {
            if matches!(child.try_wait(), Ok(Some(_))) {
                helper = None;
            }
        }
        thread::sleep(Duration::from_millis(200));
    }
    if let Some(mut child) = helper {
        let _ = child.kill();
        let _ = child.wait();
    }
}

#[cfg(not(windows))]
fn try_start_local_redis(_addr: &str, _password: &str) {}

fn probe_tcp(addr: &str) -> (bool, u128) {
    let start = Instant::now();
    if let Ok(sock) = addr.parse() {
        if TcpStream::connect_timeout(&sock, Duration::from_millis(200)).is_ok() {
            return (true, start.elapsed().as_millis());
        }
    }
    (false, 0)
}

fn probe_first(addrs: &[&str]) -> (String, bool, u128) {
    for a in addrs {
        let (ok, ms) = probe_tcp(a);
        if ok {
            return ((*a).to_string(), true, ms);
        }
    }
    (addrs[0].to_string(), false, 0)
}

fn open_url(url: &str) {
    #[cfg(windows)]
    {
        let mut cmd = Command::new("cmd");
        cmd.args(["/C", "start", "", url]);
        hide_window(&mut cmd);
        let _ = cmd.spawn();
    }
    #[cfg(not(windows))]
    {
        let _ = Command::new("xdg-open").arg(url).spawn();
    }
}

#[cfg(windows)]
fn hide_window(cmd: &mut Command) {
    cmd.creation_flags(CREATE_NO_WINDOW);
}

#[cfg(not(windows))]
fn hide_window(_cmd: &mut Command) {}

fn main() -> eframe::Result<()> {
    let options = eframe::NativeOptions {
        viewport: egui::ViewportBuilder::default()
            .with_inner_size([1120.0, 720.0])
            .with_min_inner_size([860.0, 560.0])
            .with_title("mtpsrv — Control Center"),
        ..Default::default()
    };
    eframe::run_native(
        "mtpsrv",
        options,
        Box::new(|cc| Ok(Box::new(MtpSrvApp::new(cc)))),
    )
}
