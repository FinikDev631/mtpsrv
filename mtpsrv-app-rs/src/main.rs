#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod redis_dep;
mod process_status;

use eframe::egui::{self, Color32, CornerRadius, FontData, FontDefinitions, FontFamily, Margin, RichText, Stroke, Vec2};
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

// Material Design 3 Dark Purple Tonal Palette
const MD_SURFACE: Color32 = Color32::from_rgb(0x14, 0x12, 0x18);
const MD_SURFACE_LOWEST: Color32 = Color32::from_rgb(0x0F, 0x0D, 0x13);
const MD_SURFACE_LOW: Color32 = Color32::from_rgb(0x1D, 0x1B, 0x20);
const MD_SURFACE_CONTAINER: Color32 = Color32::from_rgb(0x21, 0x1F, 0x26);
const MD_SURFACE_HIGH: Color32 = Color32::from_rgb(0x2B, 0x29, 0x30);
const MD_SURFACE_HIGHEST: Color32 = Color32::from_rgb(0x36, 0x34, 0x3B);

const MD_PRIMARY: Color32 = Color32::from_rgb(0xD0, 0xBC, 0xFF);
const MD_ON_PRIMARY: Color32 = Color32::from_rgb(0x38, 0x1E, 0x72);
const MD_PRIMARY_CONTAINER: Color32 = Color32::from_rgb(0x4F, 0x37, 0x8B);
const MD_ON_PRIMARY_CONTAINER: Color32 = Color32::from_rgb(0xEA, 0xDD, 0xFF);

const MD_SECONDARY_CONTAINER: Color32 = Color32::from_rgb(0x4A, 0x44, 0x58);
const MD_ON_SECONDARY_CONTAINER: Color32 = Color32::from_rgb(0xE8, 0xDE, 0xF8);

const MD_ON_SURFACE: Color32 = Color32::from_rgb(0xE6, 0xE0, 0xE9);
const MD_ON_SURFACE_VARIANT: Color32 = Color32::from_rgb(0xCA, 0xC4, 0xD0);
const MD_OUTLINE_VARIANT: Color32 = Color32::from_rgb(0x49, 0x45, 0x4F);

const MD_OK: Color32 = Color32::from_rgb(0xA6, 0xF3, 0xC0);
const MD_OK_CONTAINER: Color32 = Color32::from_rgb(0x1B, 0x4D, 0x31);
const MD_ERR: Color32 = Color32::from_rgb(0xF2, 0xB8, 0xB5);
const MD_ERR_CONTAINER: Color32 = Color32::from_rgb(0x8C, 0x1D, 0x18);
const MD_WARN: Color32 = Color32::from_rgb(0xF7, 0xD3, 0x88);

#[derive(Clone, Copy, PartialEq, Eq)]
enum Tab {
    Control,
    Logs,
    Tests,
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
        setup_md3_theme(&cc.egui_ctx);

        let root_dir = resolve_root_dir();
        let (mtproto_addr, admin_addr, admin_api, bot_api, public_web) = resolve_addresses(&root_dir);
        let admin_url = format!("http://{admin_addr}");
        let (redis_addr, _) = resolve_redis(&root_dir);

        let mut procs = HashMap::new();
        procs.insert("mtpsrv".into(), ManagedProc { child: None, pid: None, last_exit: String::new() });
        procs.insert("mtpsrv-admin".into(), ManagedProc { child: None, pid: None, last_exit: String::new() });

        let mut st = SharedState {
            logs: VecDeque::with_capacity(512),
            procs,
            ports: vec![
                PortStatus { name: "MTProto Сервер", addr: mtproto_addr.clone(), url: None, desc: "Клиенты Telegram (TCP / WS)", online: false, latency_ms: 0 },
                PortStatus { name: "Веб-админка", addr: admin_addr.clone(), url: Some(admin_url.clone()), desc: "Панель управления mtpsrv", online: false, latency_ms: 0 },
                PortStatus { name: "Admin API", addr: admin_api.clone(), url: None, desc: "REST API для админки и giftimport", online: false, latency_ms: 0 },
                PortStatus { name: "Bot API (190+)", addr: bot_api.clone(), url: Some(format!("http://{bot_api}")), desc: "Локальный Bot API шлюз", online: false, latency_ms: 0 },
                PortStatus { name: "Public Web", addr: public_web.clone(), url: Some(format!("http://{public_web}/healthz")), desc: "Ссылки и /healthz", online: false, latency_ms: 0 },
                PortStatus { name: "PostgreSQL", addr: "127.0.0.1:5432".into(), url: None, desc: "Основная БД", online: false, latency_ms: 0 },
                PortStatus { name: "Redis", addr: redis_addr, url: None, desc: "Кэш и доставка обновлений", online: false, latency_ms: 0 },
            ],
            running_tasks: HashMap::new(),
            admin_url,
            mtproto_addr,
            toast: None,
        };
        st.push_log("tools", LogLevel::Info, format!("mtpsrv native app (Rust) готов. Папка: {}", root_dir.display()));

        let state = Arc::new(Mutex::new(st));

        // Background port & child process health poller
        let bg_state = Arc::clone(&state);
        let bg_root = root_dir.clone();
        let bg_ctx = cc.egui_ctx.clone();
        thread::spawn(move || loop {
            let (mtp, adm, api, bot, web) = resolve_addresses(&bg_root);
            let checks = [
                ("MTProto Сервер", mtp.clone(), None, "Клиенты Telegram (TCP / WS)"),
                ("Веб-админка", adm.clone(), Some(format!("http://{adm}")), "Панель управления mtpsrv"),
                ("Admin API", api, None, "REST API для админки и giftimport"),
                ("Bot API (190+)", bot.clone(), Some(format!("http://{bot}")), "Локальный Bot API шлюз"),
                ("Public Web", web.clone(), Some(format!("http://{web}/healthz")), "Ссылки и /healthz"),
            ];
            let mut results = Vec::with_capacity(7);
            for (name, addr, url, desc) in checks {
                let (online, latency_ms) = probe_tcp(&addr);
                results.push(PortStatus { name, addr, url, desc, online, latency_ms });
            }
            let (pg_addr, pg_ok, pg_ms) = probe_first(&["127.0.0.1:5432", "127.0.0.1:15432", "127.0.0.1:55432"]);
            results.push(PortStatus { name: "PostgreSQL", addr: pg_addr, url: None, desc: "Основная БД", online: pg_ok, latency_ms: pg_ms });
            let (rd_addr, rd_password) = resolve_redis(&bg_root);
            let (rd_ok, rd_ms) = redis_dep::ping(&rd_addr, &rd_password);
            results.push(PortStatus { name: "Redis", addr: rd_addr, url: None, desc: "Кэш и доставка обновлений", online: rd_ok, latency_ms: rd_ms });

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
                        s.push_log(&name, LogLevel::Warn, format!("[launcher] {name} завершился ({code})"));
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
        // An open endpoint is not proof of process identity. Never launch a
        // competing process or stop an unmanaged listener on that basis.
        let (mtp, adm, api, bot, web) = resolve_addresses(&self.root_dir);
        let endpoints = if name == "mtpsrv" { vec![mtp, api, bot, web] } else { vec![adm] };
        if let Some(addr) = endpoints.iter().find(|addr| probe_tcp(addr).0) {
            let msg = format!("{name}: endpoint {addr} is already online; a second instance was not started.");
            if let Ok(mut s) = self.state.lock() {
                s.push_log(name, LogLevel::Warn, msg.clone());
                s.set_toast(msg);
            }
            return;
        }
        // Do not launch the server just to let it fail after repeated Redis dials.
        // Never silently switch to a different Redis instance or database.
        if name == "mtpsrv" {
            let (addr, password) = resolve_redis(&self.root_dir);
            if !redis_dep::ping(&addr, &password).0 {
                if redis_dep::is_native_dev_service(&addr) {
                    if let Ok(mut s) = self.state.lock() {
                        s.push_log("tools", LogLevel::Info, format!("[launcher] Redis {addr} is not ready; requesting start of Memurai service."));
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
        // Auto-start bundled local PostgreSQL 17 cluster (:15432) if configured and stopped.
        if (name == "mtpsrv" || name == "mtpsrv-admin")
            && self.root_dir.join("data\\pgdata\\PG_VERSION").exists()
            && !probe_tcp("127.0.0.1:15432").0
        {
            let pg_ctl = PathBuf::from(r"C:\Program Files\PostgreSQL\17\bin\pg_ctl.exe");
            if pg_ctl.exists() {
                if let Ok(mut s) = self.state.lock() {
                    s.push_log("tools", LogLevel::Info, "[launcher] автозапуск локального PostgreSQL 17 (:15432)...".into());
                }
                let mut pg = Command::new(&pg_ctl);
                pg.args([
                    "-D", &self.root_dir.join("data\\pgdata").to_string_lossy(),
                    "-l", &self.root_dir.join("data\\postgres.log").to_string_lossy(),
                    "-o", "-p 15432 -h 127.0.0.1",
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
                s.push_log(name, LogLevel::Err, format!("Бинарник не найден: {}", bin_path.display()));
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
                s.push_log(name, LogLevel::Ok, format!("[launcher] {name} запущен (PID {pid})"));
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
                s.push_log(name, LogLevel::Info, format!("[launcher] {name} (PID {pid}) остановлен"));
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
                s.push_log("tools", LogLevel::Err, format!("Не удалось создать .env: {e}"));
                s.set_toast("Ошибка создания .env");
            } else {
                let pw = generate_random_password();
                let sk = generate_hex_key();
                let tok = generate_hex_key();
                let _ = save_env_updates(&dst, &[
                    ("TELESRV_ADMIN_UI_PASSWORD", &pw),
                    ("TELESRV_ADMIN_SESSION_KEY", &sk),
                    ("TELESRV_ADMIN_API_TOKEN", &tok),
                ]);
                self.env_admin_pass = pw;
                self.env_session_key = sk;
                self.env_api_token = tok;
                s.push_log("tools", LogLevel::Ok, "Создан .env со случайным паролем админки и ключами".into());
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
                    s.push_log(&stream_name, LogLevel::Info, ">>> Проверка всех портов mtpsrv".into());
                }
                for (label, addr) in [
                    ("MTProto", mtp),
                    ("Админ-панель UI", adm),
                    ("Admin API", api),
                    ("Bot API", bot),
                    ("Public Web", web),
                ] {
                    let (ok, ms) = probe_tcp(&addr);
                    if let Ok(mut s) = state.lock() {
                        if ok {
                            s.push_log(&stream_name, LogLevel::Ok, format!("[OK] {label} ({addr}) — {ms} ms"));
                        } else {
                            s.push_log(&stream_name, LogLevel::Err, format!("[OFF] {label} ({addr}) не отвечает"));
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
                "pg_local_start" => ("Локальный PostgreSQL 17 (:15432)", r"C:\Program Files\PostgreSQL\17\bin\pg_ctl.exe".into(), vec!["-D".into(), root.join("data\\pgdata").to_string_lossy().into(), "-l".into(), root.join("data\\postgres.log").to_string_lossy().into(), "-o".into(), "-p 15432 -h 127.0.0.1".into(), "start".into()]),
                "docker_up" => ("docker compose up -d", "docker".into(), vec!["compose".into(), "-f".into(), "deploy\\docker-compose.yml".into(), "up".into(), "-d".into()]),
                "docker_down" => ("docker compose down", "docker".into(), vec!["compose".into(), "-f".into(), "deploy\\docker-compose.yml".into(), "down".into()]),
                "list_badges" => ("mtpsrv-verifymark -list-badges", root.join("bin\\mtpsrv-verifymark.exe").to_string_lossy().into(), vec!["-list-badges".into()]),
                "giftimport_dry" => {
                    let mut a = vec!["-dry-run".into(), "-dir".into(), "data\\official-gifts".into()];
                    if let Some(tok) = env_map.get("TELESRV_ADMIN_API_TOKEN") { a.push("-token".into()); a.push(tok.clone()); }
                    ("mtpsrv-giftimport -dry-run", root.join("bin\\mtpsrv-giftimport.exe").to_string_lossy().into(), a)
                }
                "giftimport_regular" => {
                    let mut a = vec!["-regular-only".into(), "-dir".into(), "data\\official-gifts".into()];
                    if let Some(tok) = env_map.get("TELESRV_ADMIN_API_TOKEN") { a.push("-token".into()); a.push(tok.clone()); }
                    ("mtpsrv-giftimport -regular-only", root.join("bin\\mtpsrv-giftimport.exe").to_string_lossy().into(), a)
                }
                "giftimport_all" => {
                    let mut a = vec!["-dir".into(), "data\\official-gifts".into()];
                    if let Some(tok) = env_map.get("TELESRV_ADMIN_API_TOKEN") { a.push("-token".into()); a.push(tok.clone()); }
                    ("mtpsrv-giftimport (все 151)", root.join("bin\\mtpsrv-giftimport.exe").to_string_lossy().into(), a)
                }
                "test_botapi" => ("go test Bot API", "go".into(), vec!["test".into(), "-v".into(), "-count=1".into(), "./internal/botapi".into(), "-run".into(), "TestExtendedBotAPIMethods".into()]),
                "test_badges" => ("go test Major/Hold Badges", "go".into(), vec!["test".into(), "-v".into(), "-count=1".into(), "./internal/app/files".into(), "-run".into(), "TestSeedVerificationBadges".into()]),
                "test_giftfetch" => ("go test giftfetch", "go".into(), vec!["test".into(), "-v".into(), "-count=1".into(), "./cmd/giftfetch".into()]),
                "test_stargifts" => ("go test Star Gifts RPC", "go".into(), vec!["test".into(), "-count=1".into(), "./internal/rpc".into(), "-run".into(), "StarGift".into()]),
                "test_admin" => ("go test Admin", "go".into(), vec!["test".into(), "-count=1".into(), "./cmd/telesrv-admin".into()]),
                _ => {
                    if let Ok(mut s) = state.lock() { s.running_tasks.remove(&act); }
                    return;
                }
            };

            if let Ok(mut s) = state.lock() {
                s.push_log(&stream_name, LogLevel::Info, format!(">>> {label}"));
            }
            let mut cmd = Command::new(&program);
            cmd.args(&args).current_dir(&root).stdout(Stdio::piped()).stderr(Stdio::piped());
            apply_env(&mut cmd, &root);
            hide_window(&mut cmd);

            match cmd.spawn() {
                Ok(mut child) => {
                    let t1 = child.stdout.take().map(|r| spawn_log_reader_join(Arc::clone(&state), stream_name.clone(), r, false));
                    let t2 = child.stderr.take().map(|r| spawn_log_reader_join(Arc::clone(&state), stream_name.clone(), r, true));
                    if let Some(h) = t1 { let _ = h.join(); }
                    if let Some(h) = t2 { let _ = h.join(); }
                    match child.wait() {
                        Ok(st) if st.success() => {
                            if let Ok(mut s) = state.lock() {
                                s.push_log(&stream_name, LogLevel::Ok, format!("<<< {label}: PASS"));
                                s.set_toast(format!("{label}: готово"));
                            }
                        }
                        Ok(st) => {
                            if let Ok(mut s) = state.lock() {
                                s.push_log(&stream_name, LogLevel::Err, format!("<<< {label}: FAIL ({st})"));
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
                        s.push_log(&stream_name, LogLevel::Err, format!("Не удалось запустить {label}: {e}"));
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

        // Snapshot state for UI rendering without holding lock across clicks
        let (admin_url, mtproto_addr, ports, proc_mtp, proc_adm, toast) = {
            let mut s = self.state.lock().unwrap();
            let toast = s.toast.as_ref().and_then(|(m, t)| {
                if t.elapsed() < Duration::from_secs(3) { Some(m.clone()) } else { None }
            });
            if toast.is_none() { s.toast = None; }
            let pm = s.procs.get("mtpsrv").map(|p| (p.pid, p.last_exit.clone())).unwrap_or((None, String::new()));
            let pa = s.procs.get("mtpsrv-admin").map(|p| (p.pid, p.last_exit.clone())).unwrap_or((None, String::new()));
            (s.admin_url.clone(), s.mtproto_addr.clone(), s.ports.clone(), pm, pa, toast)
        };
        let admin_online = ports.iter().find(|p| p.name == "Веб-админка").map(|p| p.online).unwrap_or(false);

        // MD3 Navigation Rail (left)
        egui::SidePanel::left("md3_rail")
            .resizable(false)
            .exact_width(104.0)
            .frame(egui::Frame::new().fill(MD_SURFACE_LOW).inner_margin(Margin::symmetric(8, 16)).stroke(Stroke::new(1.0_f32, MD_OUTLINE_VARIANT)))
            .show(ctx, |ui| {
                ui.vertical_centered(|ui| {
                    // Brand badge
                    let (rect, _) = ui.allocate_exact_size(Vec2::new(58.0, 50.0), egui::Sense::hover());
                    ui.painter().rect_filled(rect, CornerRadius::same(16), MD_PRIMARY_CONTAINER);
                    ui.painter().text(
                        rect.center(),
                        egui::Align2::CENTER_CENTER,
                        "MTP",
                        egui::FontId::proportional(17.0),
                        MD_ON_PRIMARY_CONTAINER,
                    );
                    ui.add_space(16.0);

                    for (tab, label) in [
                        (Tab::Control, "Пульт"),
                        (Tab::Logs, "Логи"),
                        (Tab::Tests, "Тесты"),
                        (Tab::Guide, "База знаний"),
                    ] {
                        let active = self.tab == tab;
                        let fill = if active { MD_SECONDARY_CONTAINER } else { Color32::TRANSPARENT };
                        let fg = if active { MD_ON_SECONDARY_CONTAINER } else { MD_ON_SURFACE_VARIANT };
                        let btn = egui::Button::new(RichText::new(label).size(12.5).color(fg))
                            .fill(fill)
                            .corner_radius(CornerRadius::same(16))
                            .min_size(Vec2::new(86.0, 38.0));
                        if ui.add(btn).clicked() {
                            self.tab = tab;
                        }
                        ui.add_space(6.0);
                    }
                });
            });

        // Top App Bar
        egui::TopBottomPanel::top("md3_topbar")
            .frame(egui::Frame::new().fill(MD_SURFACE_LOW).inner_margin(Margin::symmetric(22, 14)).stroke(Stroke::new(1.0_f32, MD_OUTLINE_VARIANT)))
            .show(ctx, |ui| {
                ui.horizontal(|ui| {
                    ui.vertical(|ui| {
                        let title = match self.tab {
                            Tab::Control => "Пульт управления mtpsrv",
                            Tab::Logs => "Живые логи процессов и тестов",
                            Tab::Tests => "Тесты и массовый импорт подарков",
                            Tab::Guide => "База знаний mtpsrv",
                        };
                        ui.label(RichText::new(title).size(22.0).color(MD_ON_SURFACE));
                        ui.label(RichText::new(format!("{}  |  MTProto {}", self.root_dir.display(), mtproto_addr)).size(12.0).color(MD_ON_SURFACE_VARIANT));
                    });
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if md_filled_btn(ui, "Открыть админку (:2600)").clicked() {
                            open_url(&admin_url);
                        }
                        ui.add_space(8.0);
                        let (chip_bg, chip_fg, chip_txt) = if admin_online {
                            (MD_OK_CONTAINER, MD_OK, format!("АДМИНКА ОНЛАЙН  {admin_url}"))
                        } else {
                            (MD_SURFACE_HIGHEST, MD_ON_SURFACE_VARIANT, format!("АДМИНКА OFF  {admin_url}"))
                        };
                        md_chip(ui, &chip_txt, chip_bg, chip_fg);
                    });
                });
            });

        // Central Workspace
        egui::CentralPanel::default()
            .frame(egui::Frame::new().fill(MD_SURFACE).inner_margin(Margin::same(20)))
            .show(ctx, |ui| {
                match self.tab {
                    Tab::Control => self.ui_control(ui, &admin_url, &ports, &proc_mtp, &proc_adm),
                    Tab::Logs => self.ui_logs(ui),
                    Tab::Tests => self.ui_tests(ui),
                    Tab::Guide => self.ui_guide(ui, &mtproto_addr, &admin_url),
                }
                if let Some(msg) = toast {
                    egui::Area::new(egui::Id::new("md3_toast"))
                        .anchor(egui::Align2::RIGHT_BOTTOM, Vec2::new(-20.0, -20.0))
                        .show(ctx, |ui| {
                            egui::Frame::new()
                                .fill(MD_PRIMARY_CONTAINER)
                                .corner_radius(CornerRadius::same(16))
                                .inner_margin(Margin::symmetric(16, 10))
                                .show(ui, |ui| {
                                    ui.label(RichText::new(msg).size(13.0).color(MD_ON_PRIMARY_CONTAINER));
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
        let mtp_status = process_status::classify(proc_mtp.0, ports.iter().any(|p| p.online && matches!(p.name, "MTProto Сервер" | "Admin API" | "Bot API (190+)" | "Public Web")));
        let adm_status = process_status::classify(proc_adm.0, ports.iter().any(|p| p.online && p.name == "Веб-админка"));
        egui::ScrollArea::vertical().show(ui, |ui| {
            // Process cards row
            ui.columns(2, |cols| {
                md_card(&mut cols[0], MD_SURFACE_HIGH, |ui| {
                    ui.horizontal(|ui| {
                        ui.label(RichText::new("MTProto Сервер (mtpsrv.exe)").size(16.0).color(MD_ON_SURFACE));
                        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                            process_status_chip(ui, mtp_status);
                        });
                    });
                    ui.label(RichText::new("MTProto :2398  |  Admin API :2599  |  Bot API :8081  |  Web :2401").size(12.0).color(MD_ON_SURFACE_VARIANT));
                    if !proc_mtp.1.is_empty() && mtp_status == process_status::Status::Offline {
                        ui.label(RichText::new(format!("Статус: {}", proc_mtp.1)).size(12.0).color(MD_ERR));
                    }
                    if mtp_status == process_status::Status::External {
                        ui.label(RichText::new("Порт доступен, процесс запущен вне этого пульта. Остановка и перезапуск недоступны.").size(12.0).color(MD_WARN));
                    }
                    ui.add_space(6.0);
                    ui.horizontal_wrapped(|ui| {
                        ui.add_enabled_ui(mtp_status.can_start(), |ui| {
                            if md_filled_btn(ui, "Запустить").clicked() { self.start_proc("mtpsrv"); }
                        });
                        ui.add_enabled_ui(mtp_status.can_control(), |ui| {
                            if md_tonal_btn(ui, "Перезапустить").clicked() { self.stop_proc("mtpsrv"); self.start_proc("mtpsrv"); }
                            if md_danger_btn(ui, "Остановить").clicked() { self.stop_proc("mtpsrv"); }
                        });
                        if md_outlined_btn(ui, "Логи").clicked() { self.tab = Tab::Logs; self.log_stream = "mtpsrv".into(); }
                    });
                });

                md_card(&mut cols[1], MD_SURFACE_HIGH, |ui| {
                    ui.horizontal(|ui| {
                        ui.label(RichText::new("Веб-админка (mtpsrv-admin.exe)").size(16.0).color(MD_ON_SURFACE));
                        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                            process_status_chip(ui, adm_status);
                        });
                    });
                    ui.label(RichText::new(format!("Адрес панели: {admin_url}  (тёмная тема, русский язык)")).size(12.0).color(MD_PRIMARY));
                    if !proc_adm.1.is_empty() && adm_status == process_status::Status::Offline {
                        ui.label(RichText::new(format!("Статус: {}", proc_adm.1)).size(12.0).color(MD_ERR));
                    }
                    if adm_status == process_status::Status::External {
                        ui.label(RichText::new("Порт доступен, процесс запущен вне этого пульта. Остановка и перезапуск недоступны.").size(12.0).color(MD_WARN));
                    }
                    ui.add_space(6.0);
                    ui.horizontal_wrapped(|ui| {
                        ui.add_enabled_ui(adm_status.can_start(), |ui| {
                            if md_filled_btn(ui, "Запустить").clicked() { self.start_proc("mtpsrv-admin"); }
                        });
                        ui.add_enabled_ui(adm_status.can_control(), |ui| {
                            if md_tonal_btn(ui, "Перезапустить").clicked() { self.stop_proc("mtpsrv-admin"); self.start_proc("mtpsrv-admin"); }
                            if md_danger_btn(ui, "Остановить").clicked() { self.stop_proc("mtpsrv-admin"); }
                        });
                        if md_outlined_btn(ui, "Логи").clicked() { self.tab = Tab::Logs; self.log_stream = "mtpsrv-admin".into(); }
                    });
                });
            });

            ui.add_space(14.0);

            // Infrastructure quick commands
            md_card(ui, MD_SURFACE_CONTAINER, |ui| {
                let has_env = self.root_dir.join(".env").exists();
                ui.horizontal(|ui| {
                    ui.label(RichText::new("Инфраструктура и быстрый старт").size(16.0).color(MD_ON_SURFACE));
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if has_env {
                            md_chip(ui, ".env ГОТОВ", MD_OK_CONTAINER, MD_OK);
                        } else {
                            md_chip(ui, ".env НЕ СОЗДАН", MD_ERR_CONTAINER, MD_ERR);
                        }
                    });
                });
                ui.add_space(6.0);
                ui.horizontal_wrapped(|ui| {
                    if md_filled_btn(ui, "Запустить локальный Postgres (:15432)").clicked() { self.run_task("pg_local_start", Some("tools")); }
                    if md_tonal_btn(ui, "Поднять Postgres + Redis (Docker)").clicked() { self.run_task("docker_up", Some("tools")); }
                    if md_outlined_btn(ui, "Остановить Docker БД").clicked() { self.run_task("docker_down", Some("tools")); }
                    if md_tonal_btn(ui, "Создать .env из примера").clicked() { self.run_task("init_env", None); }
                    if md_tonal_btn(ui, "Проверить метки Major/Hold").clicked() { self.run_task("list_badges", Some("tools")); }
                    if md_filled_btn(ui, "Пинг всех портов").clicked() { self.run_task("probe_ports", Some("tests")); }
                });
            });

            ui.add_space(14.0);

            // Admin credentials & session key manager (.env)
            md_card(ui, MD_SURFACE_CONTAINER, |ui| {
                ui.horizontal(|ui| {
                    ui.label(RichText::new("Ключи и пароль админки (.env)").size(16.0).color(MD_PRIMARY));
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if md_outlined_btn(ui, if self.show_secrets { "Скрыть" } else { "Показать" }).clicked() {
                            self.show_secrets = !self.show_secrets;
                        }
                    });
                });
                ui.add_space(8.0);
                egui::Grid::new("env_creds_grid").num_columns(3).spacing([10.0, 8.0]).show(ui, |ui| {
                    ui.label(RichText::new("Пароль админки (автогенерация)").size(12.5).color(MD_ON_SURFACE_VARIANT));
                    ui.add(egui::TextEdit::singleline(&mut self.env_admin_pass).password(!self.show_secrets).desired_width(320.0));
                    ui.horizontal(|ui| {
                        if md_outlined_btn(ui, "Копировать").clicked() {
                            ui.ctx().copy_text(self.env_admin_pass.clone());
                            if let Ok(mut s) = self.state.lock() { s.set_toast("Пароль админки скопирован"); }
                        }
                        if md_tonal_btn(ui, "Новый").clicked() {
                            self.env_admin_pass = generate_random_password();
                        }
                    });
                    ui.end_row();

                    ui.label(RichText::new("Сессионный ключ (SESSION_KEY)").size(12.5).color(MD_ON_SURFACE_VARIANT));
                    ui.add(egui::TextEdit::singleline(&mut self.env_session_key).password(!self.show_secrets).desired_width(320.0));
                    ui.horizontal(|ui| {
                        if md_outlined_btn(ui, "Копировать").clicked() {
                            ui.ctx().copy_text(self.env_session_key.clone());
                            if let Ok(mut s) = self.state.lock() { s.set_toast("Сессионный ключ скопирован"); }
                        }
                        if md_tonal_btn(ui, "Новый").clicked() {
                            self.env_session_key = generate_hex_key();
                        }
                    });
                    ui.end_row();

                    ui.label(RichText::new("Admin API Token").size(12.5).color(MD_ON_SURFACE_VARIANT));
                    ui.add(egui::TextEdit::singleline(&mut self.env_api_token).password(!self.show_secrets).desired_width(320.0));
                    ui.horizontal(|ui| {
                        if md_outlined_btn(ui, "Копировать").clicked() {
                            ui.ctx().copy_text(self.env_api_token.clone());
                            if let Ok(mut s) = self.state.lock() { s.set_toast("Admin API токен скопирован"); }
                        }
                        if md_tonal_btn(ui, "Новый").clicked() {
                            self.env_api_token = generate_hex_key();
                        }
                    });
                    ui.end_row();
                });
                ui.add_space(8.0);
                ui.horizontal_wrapped(|ui| {
                    if md_filled_btn(ui, "Сохранить ключи в .env").clicked() {
                        match save_env_updates(&self.root_dir.join(".env"), &[
                            ("TELESRV_ADMIN_UI_PASSWORD", &self.env_admin_pass),
                            ("TELESRV_ADMIN_SESSION_KEY", &self.env_session_key),
                            ("TELESRV_ADMIN_API_TOKEN", &self.env_api_token),
                        ]) {
                            Ok(()) => {
                                if let Ok(mut s) = self.state.lock() {
                                    s.push_log("tools", LogLevel::Ok, "Ключи и пароль админки сохранены в .env (перезапустите mtpsrv-admin)".into());
                                    s.set_toast("Сохранено в .env");
                                }
                            }
                            Err(e) => {
                                if let Ok(mut s) = self.state.lock() {
                                    s.push_log("tools", LogLevel::Err, format!("Ошибка записи .env: {e}"));
                                    s.set_toast("Ошибка записи .env");
                                }
                            }
                        }
                    }
                    if md_tonal_btn(ui, "Перечитать из .env").clicked() {
                        let m = parse_dot_env(&self.root_dir.join(".env"));
                        self.env_admin_pass = m.get("TELESRV_ADMIN_UI_PASSWORD").cloned().unwrap_or_default();
                        self.env_session_key = m.get("TELESRV_ADMIN_SESSION_KEY").cloned().unwrap_or_default();
                        self.env_api_token = m.get("TELESRV_ADMIN_API_TOKEN").cloned().unwrap_or_default();
                        if let Ok(mut s) = self.state.lock() { s.set_toast("Загружено из .env"); }
                    }
                });
            });

            ui.add_space(14.0);

            // Live port table
            md_card(ui, MD_SURFACE_CONTAINER, |ui| {
                ui.label(RichText::new("Живой статус портов (автопроверка каждую секунду)").size(16.0).color(MD_ON_SURFACE));
                ui.add_space(8.0);
                for p in ports {
                    egui::Frame::new()
                        .fill(MD_SURFACE_LOW)
                        .corner_radius(CornerRadius::same(14))
                        .inner_margin(Margin::symmetric(14, 10))
                        .stroke(Stroke::new(1.0_f32, MD_OUTLINE_VARIANT))
                        .show(ui, |ui| {
                            ui.horizontal(|ui| {
                                ui.vertical(|ui| {
                                    ui.label(RichText::new(p.name).size(14.0).color(MD_ON_SURFACE));
                                    let latency = if p.online { format!("{}  ({} ms)", p.addr, p.latency_ms) } else { p.addr.clone() };
                                    ui.label(RichText::new(format!("{latency}  —  {}", p.desc)).size(12.0).color(MD_ON_SURFACE_VARIANT));
                                });
                                ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                                    if p.online {
                                        md_chip(ui, "ONLINE", MD_OK_CONTAINER, MD_OK);
                                    } else {
                                        md_chip(ui, "OFFLINE", MD_SURFACE_HIGHEST, MD_ON_SURFACE_VARIANT);
                                    }
                                    if let Some(u) = &p.url {
                                        if md_outlined_btn(ui, "Открыть").clicked() {
                                            open_url(u);
                                        }
                                    }
                                });
                            });
                        });
                    ui.add_space(6.0);
                }
            });
        });
    }

    fn ui_logs(&mut self, ui: &mut egui::Ui) {
        md_card(ui, MD_SURFACE_CONTAINER, |ui| {
            ui.horizontal_wrapped(|ui| {
                for (key, label) in [
                    ("all", "Все"),
                    ("mtpsrv", "mtpsrv"),
                    ("mtpsrv-admin", "mtpsrv-admin"),
                    ("tools", "Утилиты"),
                    ("tests", "Тесты"),
                ] {
                    let active = self.log_stream == key;
                    let btn = egui::Button::new(RichText::new(label).size(12.5).color(if active { MD_ON_SECONDARY_CONTAINER } else { MD_ON_SURFACE_VARIANT }))
                        .fill(if active { MD_SECONDARY_CONTAINER } else { MD_SURFACE_LOW })
                        .corner_radius(CornerRadius::same(16))
                        .min_size(Vec2::new(64.0, 32.0));
                    if ui.add(btn).clicked() {
                        self.log_stream = key.into();
                    }
                }
                ui.add_space(10.0);
                ui.add(egui::TextEdit::singleline(&mut self.log_filter).hint_text("Фильтр по тексту...").desired_width(180.0));
                if md_tonal_btn(ui, if self.auto_scroll { "Автопрокрутка: ВКЛ" } else { "Автопрокрутка: ВЫКЛ" }).clicked() {
                    self.auto_scroll = !self.auto_scroll;
                }
                if md_danger_btn(ui, "Очистить").clicked() {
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
                .filter(|l| q.is_empty() || l.text.to_lowercase().contains(&q) || l.stream.to_lowercase().contains(&q))
                .cloned()
                .collect()
        };

        egui::Frame::new()
            .fill(MD_SURFACE_LOWEST)
            .corner_radius(CornerRadius::same(18))
            .inner_margin(Margin::same(14))
            .stroke(Stroke::new(1.0_f32, MD_OUTLINE_VARIANT))
            .show(ui, |ui| {
                egui::ScrollArea::vertical()
                    .stick_to_bottom(self.auto_scroll)
                    .auto_shrink([false, false])
                    .show(ui, |ui| {
                        if lines.is_empty() {
                            ui.label(RichText::new("Логов пока нет. Запусти сервер, админку или любой тест.").color(MD_ON_SURFACE_VARIANT));
                        } else {
                            for l in &lines {
                                let color = match l.level {
                                    LogLevel::Ok => MD_OK,
                                    LogLevel::Err => MD_ERR,
                                    LogLevel::Warn => MD_WARN,
                                    LogLevel::Info => MD_PRIMARY,
                                    LogLevel::Out => MD_ON_SURFACE,
                                };
                                ui.label(
                                    RichText::new(format!("[{}] {}", l.stream, l.text))
                                        .family(FontFamily::Monospace)
                                        .size(12.5)
                                        .color(color),
                                );
                            }
                        }
                    });
            });
    }

    fn ui_tests(&mut self, ui: &mut egui::Ui) {
        egui::ScrollArea::vertical().show(ui, |ui| {
            md_card(ui, MD_SURFACE_CONTAINER, |ui| {
                ui.label(RichText::new("Тестирование и диагностика (вывод сразу идёт в «Логи»)").size(16.0).color(MD_ON_SURFACE));
                ui.add_space(10.0);
                ui.horizontal_wrapped(|ui| {
                    if md_filled_btn(ui, "Пинг всех портов").clicked() { self.run_task("probe_ports", Some("tests")); }
                    if md_tonal_btn(ui, "Тест Bot API (190+ методов)").clicked() { self.run_task("test_botapi", Some("tests")); }
                    if md_tonal_btn(ui, "Тест меток Major / Hold").clicked() { self.run_task("test_badges", Some("tests")); }
                    if md_tonal_btn(ui, "Тест giftfetch").clicked() { self.run_task("test_giftfetch", Some("tests")); }
                    if md_tonal_btn(ui, "Тест Star Gifts RPC").clicked() { self.run_task("test_stargifts", Some("tests")); }
                    if md_tonal_btn(ui, "Тест Admin backend").clicked() { self.run_task("test_admin", Some("tests")); }
                });
            });

            ui.add_space(14.0);

            md_card(ui, MD_SURFACE_CONTAINER, |ui| {
                let has_gifts = self.root_dir.join("data\\official-gifts\\manifest.json").exists();
                ui.horizontal(|ui| {
                    ui.label(RichText::new("Массовый импорт официальных подарков (151 шт., 124 NFT)").size(16.0).color(MD_ON_SURFACE));
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if has_gifts {
                            md_chip(ui, "data\\official-gifts ГОТОВ", MD_PRIMARY_CONTAINER, MD_ON_PRIMARY_CONTAINER);
                        } else {
                            md_chip(ui, "НЕТ СНАПШОТА", MD_ERR_CONTAINER, MD_ERR);
                        }
                    });
                });
                ui.label(RichText::new("Перед импортом запусти mtpsrv.exe и укажи TELESRV_ADMIN_API_TOKEN в .env").size(12.0).color(MD_ON_SURFACE_VARIANT));
                ui.add_space(8.0);
                ui.horizontal_wrapped(|ui| {
                    if md_outlined_btn(ui, "Пробный прогон (Dry Run)").clicked() { self.run_task("giftimport_dry", Some("tools")); }
                    if md_tonal_btn(ui, "Импорт 11 обычных").clicked() { self.run_task("giftimport_regular", Some("tools")); }
                    if md_filled_btn(ui, "Импортировать все 151 (с NFT)").clicked() { self.run_task("giftimport_all", Some("tools")); }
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
        let adm_line = format!("Веб-админка работает по адресу: {admin_url} (логин: admin, пароль/ключи — на вкладке Пульт).");

        let articles = [
            KbArticle {
                category: "Архитектура",
                title: "Что такое mtpsrv и как всё устроено",
                summary: "mtpsrv — независимый Telegram-совместимый MTProto-сервер (Go 1.26, слой TL 232, системный аккаунт @mtpsrv).",
                bullets: &[
                    &mtp_line,
                    &adm_line,
                    "Admin API: 127.0.0.1:2599 | Bot API (190+ методов): 127.0.0.1:8081 | Public Web /healthz: 127.0.0.1:2401.",
                    "БД: выделенный локальный PostgreSQL 17 на 127.0.0.1:15432 (data\\pgdata) + локальный Redis на 127.0.0.1:6399.",
                ],
                command: None,
            },
            KbArticle {
                category: "Подключение",
                title: "Как подключить клиент Telegram к mtpsrv",
                summary: "Подключите любой кастомный MTProto-клиент (Telegram Desktop / OwpenGram / Kotatogram) к адресу вашего сервера.",
                bullets: &[
                    "Адрес MTProto-сервера по умолчанию: 127.0.0.1:2398 (DC 2).",
                    "Публичный RSA-ключ сервера генерируется при первом старте: data\\server_rsa.pub.pem.",
                    "Код входа в dev-режиме: 12345. Системный аккаунт уведомлений: mtpsrv (@mtpsrv).",
                ],
                command: None,
            },
            KbArticle {
                category: "Админка и БД",
                title: "Адреса админки, пароль, сессионный ключ и автозапуск БД",
                summary: "Статус, пароль админки и сессионный ключ управляются прямо на вкладке «Пульт».",
                bullets: &[
                    "Когда mtpsrv-admin.exe поднялся, чип в шапке становится зелёным (АДМИНКА ОНЛАЙН).",
                    "Локальный PostgreSQL (:15432) запускается автоматически при старте mtpsrv.exe.",
                    "Админка полностью перерисована в уникальной MD3 Purple теме mtpsrv (свой логотип, сплит-экран входа, русский язык).",
                ],
                command: Some("http://127.0.0.1:2600"),
            },
            KbArticle {
                category: "Подарки",
                title: "Официальные подарки Telegram (giftfetch + 151 подарок)",
                summary: "В data\\official-gifts уже сохранён полный снапшот: 151 подарок, 124 NFT-сета, 8 810 проверенных .tgs.",
                bullets: &[
                    "Импорт всех 151 подарков — кнопкой «Импорт всех (giftfetch)» в админке → Подарки или на вкладке «Тесты» здесь.",
                    "Реальные цвета карточек (background), редкости (Uncommon/Rare/Epic/Legendary), коллекции, апгрейд в NFT, офферы, аукционы.",
                    "Обновить снапшот из Telegram по QR-коду: bin\\mtpsrv-giftfetch.exe -login-qr.",
                ],
                command: Some(r".\scripts\import-all-gifts.ps1"),
            },
            KbArticle {
                category: "Метки",
                title: "Прозрачные векторные метки Major и Hold",
                summary: "4 идеально симметричные 512x512 TGS-розетки с прозрачным вырезом (even-odd) вшиты в mtpsrv.exe.",
                bullets: &[
                    "major           doc_id = 920000000000007701 — синяя прозрачная розетка с вырезом короны.",
                    "hold            doc_id = 920000000000007702 — синяя прозрачная розетка с вырезом 4-лучевой звезды.",
                    "major_adaptive  doc_id = 920000000000007703 — адаптивная прозрачная (text_color=true).",
                    "hold_adaptive   doc_id = 920000000000007704 — адаптивная прозрачная (text_color=true).",
                    "При старте сервера автоматически обновляются и регистрируются в verification_icons.",
                ],
                command: Some(r".\bin\mtpsrv-verifymark.exe -list-badges"),
            },
            KbArticle {
                category: "Bot API",
                title: "Локальный Telegram Bot API (190+ методов, порт 8081)",
                summary: "Совместим с aiogram, python-telegram-bot, grammY, telethon.",
                bullets: &[
                    "URL: http://127.0.0.1:8081/bot<TOKEN>/<method>.",
                    "Реальная привязка: verifyUser, verifyChat, removeUserVerification, removeChatVerification, инвайт-ссылки, заявки, deleteMessages, стикерпаки, подарки.",
                ],
                command: Some("http://127.0.0.1:8081/bot<TOKEN>/verifyUser?user_id=<ID>&custom_description=Major+Hold"),
            },
            KbArticle {
                category: "Решение проблем",
                title: "Частые ошибки запуска и быстрые решения",
                summary: "Если процесс упал — открой «Логи» и посмотри строку ERROR.",
                bullets: &[
                    "Refused on :15432 → Нажми «Запустить локальный Postgres (:15432)» на Пульте (не конфликтует с системным 5432).",
                    "SESSION_KEY / PASSWORD is required → Открой блок «Ключи и пароль админки (.env)» на Пульте, нажми «Новый» и «Сохранить ключи в .env».",
                    "Клиент не подключается → Проверь, что порт 2398 ONLINE, а в настройках клиента указан публичный ключ из data\\server_rsa.pub.pem.",
                ],
                command: Some(r".\scripts\build-mtpsrv.ps1"),
            },
        ];

        md_card(ui, MD_SURFACE_CONTAINER, |ui| {
            ui.horizontal_wrapped(|ui| {
                ui.add(
                    egui::TextEdit::singleline(&mut self.kb_query)
                        .hint_text("Поиск по базе знаний (порт, Major, 2398, подарки, Bot API)...")
                        .desired_width(360.0),
                );
                if !self.kb_query.is_empty() && md_outlined_btn(ui, "Сброс").clicked() {
                    self.kb_query.clear();
                }
            });
            ui.add_space(8.0);
            ui.horizontal_wrapped(|ui| {
                for cat in ["Все", "Архитектура", "Подключение", "Админка и БД", "Подарки", "Метки", "Bot API", "Решение проблем"] {
                    let active = self.kb_category == cat;
                    let btn = egui::Button::new(
                        RichText::new(cat).size(12.0).color(if active { MD_ON_SECONDARY_CONTAINER } else { MD_ON_SURFACE_VARIANT }),
                    )
                    .fill(if active { MD_SECONDARY_CONTAINER } else { MD_SURFACE_LOW })
                    .corner_radius(CornerRadius::same(14))
                    .min_size(Vec2::new(0.0, 30.0));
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
                    let hay = format!("{} {} {} {} {}", art.category, art.title, art.summary, art.bullets.join(" "), art.command.unwrap_or("")).to_lowercase();
                    if !hay.contains(&q) {
                        continue;
                    }
                }
                shown += 1;
                md_card(ui, MD_SURFACE_HIGH, |ui| {
                    ui.horizontal(|ui| {
                        ui.label(RichText::new(art.title).size(16.0).color(MD_PRIMARY));
                        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                            md_chip(ui, art.category, MD_PRIMARY_CONTAINER, MD_ON_PRIMARY_CONTAINER);
                        });
                    });
                    ui.label(RichText::new(art.summary).size(13.0).color(MD_ON_SURFACE));
                    ui.add_space(6.0);
                    for b in art.bullets {
                        ui.label(RichText::new(format!("• {b}")).size(12.5).color(MD_ON_SURFACE_VARIANT));
                    }
                    if let Some(cmd) = art.command {
                        ui.add_space(8.0);
                        egui::Frame::new()
                            .fill(MD_SURFACE_LOWEST)
                            .corner_radius(CornerRadius::same(12))
                            .inner_margin(Margin::symmetric(12, 8))
                            .stroke(Stroke::new(1.0_f32, MD_OUTLINE_VARIANT))
                            .show(ui, |ui| {
                                ui.horizontal(|ui| {
                                    ui.label(RichText::new(cmd).family(FontFamily::Monospace).size(12.0).color(MD_ON_PRIMARY_CONTAINER));
                                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                                        if md_tonal_btn(ui, "Копировать").clicked() {
                                            ui.ctx().copy_text(cmd.to_string());
                                            if let Ok(mut s) = self.state.lock() {
                                                s.set_toast("Скопировано в буфер обмена");
                                            }
                                        }
                                    });
                                });
                            });
                    }
                });
                ui.add_space(10.0);
            }
            if shown == 0 {
                md_card(ui, MD_SURFACE_CONTAINER, |ui| {
                    ui.label(RichText::new("По этому запросу ничего не найдено.").color(MD_ON_SURFACE_VARIANT));
                });
            }
        });
    }
}

// --- MD3 UI helpers ---

fn process_status_chip(ui: &mut egui::Ui, status: process_status::Status) {
    use process_status::Status;
    match status {
        Status::Managed(pid, true) => md_chip(ui, &format!("РАБОТАЕТ · PID {pid}"), MD_OK_CONTAINER, MD_OK),
        Status::Managed(pid, false) => md_chip(ui, &format!("PID {pid} · НЕТ СВЯЗИ"), MD_SURFACE_HIGHEST, MD_WARN),
        Status::External => md_chip(ui, "ОНЛАЙН · ВНЕ ПУЛЬТА", MD_OK_CONTAINER, MD_OK),
        Status::Offline => md_chip(ui, "ОСТАНОВЛЕН", MD_SURFACE_HIGHEST, MD_ON_SURFACE_VARIANT),
    }
}

fn md_card(ui: &mut egui::Ui, fill: Color32, add_contents: impl FnOnce(&mut egui::Ui)) {
    egui::Frame::new()
        .fill(fill)
        .corner_radius(CornerRadius::same(22))
        .inner_margin(Margin::same(18))
        .stroke(Stroke::new(1.0_f32, MD_OUTLINE_VARIANT))
        .show(ui, |ui| {
            ui.set_width(ui.available_width());
            add_contents(ui);
        });
}

fn md_filled_btn(ui: &mut egui::Ui, label: &str) -> egui::Response {
    ui.add(
        egui::Button::new(RichText::new(label).size(13.0).color(MD_ON_PRIMARY))
            .fill(MD_PRIMARY)
            .corner_radius(CornerRadius::same(18))
            .min_size(Vec2::new(0.0, 34.0)),
    )
}

fn md_tonal_btn(ui: &mut egui::Ui, label: &str) -> egui::Response {
    ui.add(
        egui::Button::new(RichText::new(label).size(13.0).color(MD_ON_SECONDARY_CONTAINER))
            .fill(MD_SECONDARY_CONTAINER)
            .corner_radius(CornerRadius::same(18))
            .min_size(Vec2::new(0.0, 34.0)),
    )
}

fn md_outlined_btn(ui: &mut egui::Ui, label: &str) -> egui::Response {
    ui.add(
        egui::Button::new(RichText::new(label).size(13.0).color(MD_PRIMARY))
            .fill(Color32::TRANSPARENT)
            .stroke(Stroke::new(1.2_f32, MD_OUTLINE_VARIANT))
            .corner_radius(CornerRadius::same(18))
            .min_size(Vec2::new(0.0, 34.0)),
    )
}

fn md_danger_btn(ui: &mut egui::Ui, label: &str) -> egui::Response {
    ui.add(
        egui::Button::new(RichText::new(label).size(13.0).color(MD_ERR))
            .fill(MD_ERR_CONTAINER)
            .corner_radius(CornerRadius::same(18))
            .min_size(Vec2::new(0.0, 34.0)),
    )
}

fn md_chip(ui: &mut egui::Ui, text: &str, fill: Color32, fg: Color32) {
    egui::Frame::new()
        .fill(fill)
        .corner_radius(CornerRadius::same(12))
        .inner_margin(Margin::symmetric(10, 4))
        .show(ui, |ui| {
            ui.label(RichText::new(text).size(11.5).color(fg));
        });
}

// --- Fonts & MD3 Theme ---

fn setup_fonts(ctx: &egui::Context) {
    let mut fonts = FontDefinitions::default();
    if let Ok(bytes) = std::fs::read(r"C:\Windows\Fonts\segoeuib.ttf") {
        fonts.font_data.insert("segoe_bold".into(), Arc::new(FontData::from_owned(bytes)));
        fonts.families.entry(FontFamily::Proportional).or_default().insert(0, "segoe_bold".into());
    } else if let Ok(bytes) = std::fs::read(r"C:\Windows\Fonts\arialbd.ttf") {
        fonts.font_data.insert("arial_bold".into(), Arc::new(FontData::from_owned(bytes)));
        fonts.families.entry(FontFamily::Proportional).or_default().insert(0, "arial_bold".into());
    }
    if let Ok(bytes) = std::fs::read(r"C:\Windows\Fonts\consolab.ttf") {
        fonts.font_data.insert("consola_bold".into(), Arc::new(FontData::from_owned(bytes)));
        fonts.families.entry(FontFamily::Monospace).or_default().insert(0, "consola_bold".into());
    }
    ctx.set_fonts(fonts);
}

fn setup_md3_theme(ctx: &egui::Context) {
    let mut v = egui::Visuals::dark();
    v.window_fill = MD_SURFACE;
    v.panel_fill = MD_SURFACE;
    v.extreme_bg_color = MD_SURFACE_LOWEST;
    v.faint_bg_color = MD_SURFACE_LOW;
    v.selection.bg_fill = MD_PRIMARY_CONTAINER;
    v.selection.stroke = Stroke::new(1.0_f32, MD_PRIMARY);
    v.widgets.noninteractive.bg_fill = MD_SURFACE_CONTAINER;
    v.widgets.noninteractive.fg_stroke = Stroke::new(1.0_f32, MD_ON_SURFACE);
    v.widgets.inactive.bg_fill = MD_SURFACE_HIGH;
    v.widgets.inactive.fg_stroke = Stroke::new(1.0_f32, MD_ON_SURFACE);
    v.widgets.hovered.bg_fill = MD_SURFACE_HIGHEST;
    v.widgets.hovered.fg_stroke = Stroke::new(1.0_f32, MD_PRIMARY);
    v.widgets.active.bg_fill = MD_PRIMARY_CONTAINER;
    v.widgets.active.fg_stroke = Stroke::new(1.0_f32, MD_ON_PRIMARY_CONTAINER);
    ctx.set_visuals(v);
}

// --- Process / Env / Network helpers ---

fn spawn_log_reader<R: std::io::Read + Send + 'static>(state: Arc<Mutex<SharedState>>, stream: String, r: R, is_err: bool) {
    let _ = spawn_log_reader_join(state, stream, r, is_err);
}

fn spawn_log_reader_join<R: std::io::Read + Send + 'static>(state: Arc<Mutex<SharedState>>, stream: String, r: R, is_err: bool) -> thread::JoinHandle<()> {
    thread::spawn(move || {
        let reader = BufReader::new(r);
        for line in reader.lines().map_while(Result::ok) {
            let low = line.to_lowercase();
            let lvl = if low.contains("error") || low.contains("fatal") || low.contains("fail") {
                LogLevel::Err
            } else if low.contains("warn") {
                LogLevel::Warn
            } else if low.contains("pass") || low.contains("ready") || low.contains("listening") || low.starts_with("ok") {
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
            if dir.file_name().map(|n| n.eq_ignore_ascii_case("bin")).unwrap_or(false) {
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
    let Ok(raw) = std::fs::read_to_string(path) else { return map; };
    for line in raw.lines() {
        let t = line.trim();
        if t.is_empty() || t.starts_with('#') { continue; }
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
        h.write_u128(std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH).unwrap_or_default().as_nanos());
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
        let v = inherited.as_deref().or_else(|| env.get(key).map(String::as_str)).unwrap_or("").trim();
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

// Read exactly the endpoint the server will use, respecting inherited env.
fn resolve_redis(root: &Path) -> (String, String) {
    let file = parse_dot_env(&root.join(".env"));
    let process_addr = std::env::var("TELESRV_REDIS_ADDR").ok();
    let addr = redis_dep::configured_addr(process_addr.as_deref(), file.get("TELESRV_REDIS_ADDR").map(String::as_str));
    let password = std::env::var("TELESRV_REDIS_PASSWORD").ok()
        .or_else(|| file.get("TELESRV_REDIS_PASSWORD").cloned()).unwrap_or_default();
    (addr, password)
}

// The service is user-installed. Do not start a second Redis instance, change its
// data directory, elevate privileges, or kill a service in START_PENDING.
#[cfg(windows)]
fn try_start_local_redis(addr: &str, password: &str) {
    if !redis_dep::is_native_dev_service(addr) { return; }
    let mut cmd = Command::new("sc.exe");
    cmd.args(["start", "Memurai"]).stdin(Stdio::null()).stdout(Stdio::null()).stderr(Stdio::null());
    hide_window(&mut cmd);
    let mut helper = cmd.spawn().ok();
    let deadline = Instant::now() + Duration::from_secs(5);
    while Instant::now() < deadline {
        if redis_dep::ping(addr, password).0 { break; }
        if let Some(child) = helper.as_mut() {
            if matches!(child.try_wait(), Ok(Some(_))) { helper = None; }
        }
        thread::sleep(Duration::from_millis(200));
    }
    if let Some(mut child) = helper {
        // This is only the short-lived sc.exe client, not the Redis service.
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
            .with_inner_size([1160.0, 760.0])
            .with_min_inner_size([860.0, 560.0])
            .with_title("mtpsrv — MD3 Пульт управления (Rust)"),
        ..Default::default()
    };
    eframe::run_native(
        "mtpsrv",
        options,
        Box::new(|cc| Ok(Box::new(MtpSrvApp::new(cc)))),
    )
}
