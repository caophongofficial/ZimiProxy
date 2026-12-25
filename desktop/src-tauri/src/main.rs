// ZimiProxy Manager — desktop client.
//
// Cửa sổ không viền kiểu ZimiFB/Prism (`decorations: false`, `transparent: true`):
// thanh tiêu đề, nút thu nhỏ / phóng to / đóng và vùng kéo đều do giao diện tự vẽ.
// Toàn bộ giao tiếp mạng đi qua Rust (reqwest + rustls), phiên quản trị chỉ giữ
// mã phiên `zm_admin` trong bộ nhớ (và tệp session.json khi bật "Ghi nhớ đăng nhập").
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use std::fs;
use std::path::{Path, PathBuf};
use std::sync::Mutex;
use std::time::{Duration, Instant};
use tauri::{AppHandle, Manager, WebviewWindow};
use url::Url;

const DEFAULT_SERVER: &str = "https://your-server.example:26742";
const APP_VERSION: &str = "1.0.0";

#[derive(Clone, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
struct Settings {
    server: String,
    theme: String,
    accent: String,
    density: String,
    glass: bool,
    refresh_sec: u64,
    format: String,
    copy_format: String,
    show_passwords: bool,
    auto_copy: bool,
    accept_self_signed: bool,
    remember: bool,
    pinned: Vec<String>,
}

impl Default for Settings {
    fn default() -> Self {
        Self {
            server: DEFAULT_SERVER.to_string(),
            theme: "dark".to_string(),
            accent: "prism".to_string(),
            density: "comfortable".to_string(),
            glass: true,
            refresh_sec: 3,
            format: "http".to_string(),
            copy_format: "url".to_string(),
            show_passwords: false,
            auto_copy: false,
            accept_self_signed: true,
            remember: true,
            pinned: Vec::new(),
        }
    }
}

struct Inner {
    server: String,
    token: Option<String>,
}

struct Store {
    dir: PathBuf,
    inner: Mutex<Inner>,
    settings: Mutex<Settings>,
    http_insecure: reqwest::Client,
    http_secure: reqwest::Client,
}

fn build_client(accept_self_signed: bool) -> reqwest::Client {
    let mut builder = reqwest::Client::builder()
        .connect_timeout(Duration::from_secs(8))
        .timeout(Duration::from_secs(20))
        .pool_idle_timeout(Duration::from_secs(90))
        .tcp_keepalive(Duration::from_secs(30))
        .user_agent(format!("ZimiProxyManager/{APP_VERSION}"));
    if accept_self_signed {
        builder = builder.danger_accept_invalid_certs(true);
    }
    builder.build().unwrap_or_else(|_| reqwest::Client::new())
}

fn read_json_file(path: &Path) -> Option<Value> {
    let raw = fs::read_to_string(path).ok()?;
    let raw = raw.trim_start_matches('\u{feff}');
    serde_json::from_str(raw).ok()
}

fn write_json_file(path: &Path, value: &Value) -> Result<(), String> {
    if let Some(parent) = path.parent() {
        let _ = fs::create_dir_all(parent);
    }
    let data = serde_json::to_vec_pretty(value).map_err(|e| e.to_string())?;
    let tmp = path.with_extension("json.tmp");
    fs::write(&tmp, &data).map_err(|e| format!("không ghi được tệp cấu hình: {e}"))?;
    if fs::rename(&tmp, path).is_err() {
        let _ = fs::remove_file(path);
        fs::rename(&tmp, path).map_err(|e| format!("không ghi được tệp cấu hình: {e}"))?;
    }
    Ok(())
}

impl Store {
    fn new(dir: PathBuf) -> Self {
        let _ = fs::create_dir_all(&dir);
        let mut settings = read_json_file(&dir.join("settings.json"))
            .and_then(|v| serde_json::from_value::<Settings>(v).ok())
            .unwrap_or_default();
        if normalize_server(&settings.server).is_err() {
            settings.server = DEFAULT_SERVER.to_string();
        }
        Self {
            dir,
            inner: Mutex::new(Inner {
                server: settings.server.clone(),
                token: None,
            }),
            settings: Mutex::new(settings),
            http_insecure: build_client(true),
            http_secure: build_client(false),
        }
    }

    fn client(&self, accept_self_signed: bool) -> reqwest::Client {
        if accept_self_signed {
            self.http_insecure.clone()
        } else {
            self.http_secure.clone()
        }
    }

    fn accept_self_signed(&self) -> bool {
        self.settings.lock().map(|s| s.accept_self_signed).unwrap_or(true)
    }

    fn auth(&self) -> Option<(String, String)> {
        let guard = self.inner.lock().ok()?;
        guard
            .token
            .as_ref()
            .map(|token| (guard.server.clone(), token.clone()))
    }

    fn set_auth(&self, server: &str, token: &str) {
        if let Ok(mut guard) = self.inner.lock() {
            guard.server = server.to_string();
            guard.token = Some(token.to_string());
        }
    }

    fn clear_auth(&self) {
        if let Ok(mut guard) = self.inner.lock() {
            guard.token = None;
        }
        let _ = fs::remove_file(self.dir.join("session.json"));
    }

    fn save_settings_file(&self, settings: &Settings) {
        if let Ok(value) = serde_json::to_value(settings) {
            let _ = write_json_file(&self.dir.join("settings.json"), &value);
        }
    }
}

fn normalize_server(raw: &str) -> Result<String, String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Err("Vui lòng nhập địa chỉ máy chủ.".into());
    }
    let with_scheme = if trimmed.contains("://") {
        trimmed.to_string()
    } else {
        format!("https://{trimmed}")
    };
    let url = Url::parse(&with_scheme).map_err(|_| "Địa chỉ máy chủ không hợp lệ.".to_string())?;
    match url.scheme() {
        "https" | "http" => {}
        _ => return Err("Chỉ hỗ trợ địa chỉ http:// hoặc https://.".into()),
    }
    if url.host_str().is_none() {
        return Err("Địa chỉ máy chủ không hợp lệ.".into());
    }
    if url.query().is_some() || url.fragment().is_some() {
        return Err("Địa chỉ máy chủ không được chứa ? hoặc #.".into());
    }
    let mut base = url.to_string();
    while base.ends_with('/') {
        base.pop();
    }
    Ok(base)
}

async fn send_retry<F>(make: F) -> Result<reqwest::Response, reqwest::Error>
where
    F: Fn() -> reqwest::RequestBuilder,
{
    let mut attempt = 0u32;
    loop {
        attempt += 1;
        match make().send().await {
            Ok(resp) => return Ok(resp),
            Err(err) => {
                // Cổng công khai của sandbox (Altare) thỉnh thoảng đóng kết nối
                // ngay lúc bắt tay TLS. Thử lại vài lần là qua.
                if attempt < 3 && err.is_connect() {
                    tokio::time::sleep(Duration::from_millis(if attempt == 1 { 150 } else { 450 })).await;
                    continue;
                }
                return Err(err);
            }
        }
    }
}

fn net_err(err: reqwest::Error) -> String {
    let low = err.to_string().to_lowercase();
    if low.contains("certificate")
        || low.contains("unknownissuer")
        || low.contains("invalid peer")
        || low.contains("tls")
        || low.contains("handshake")
    {
        "Chứng chỉ máy chủ không hợp lệ. Hãy bật “Chấp nhận chứng chỉ tự ký” trong Cài đặt.".into()
    } else if err.is_timeout() {
        "Máy chủ phản hồi quá chậm. Vui lòng thử lại.".into()
    } else if err.is_connect() {
        "Không kết nối được máy chủ. Kiểm tra địa chỉ máy chủ và kết nối mạng.".into()
    } else {
        format!("Lỗi kết nối máy chủ: {err}")
    }
}

async fn read_error(resp: reqwest::Response) -> (u16, String) {
    let status = resp.status().as_u16();
    let text = resp.text().await.unwrap_or_default();
    let message = serde_json::from_str::<Value>(&text)
        .ok()
        .and_then(|v| v.get("error").and_then(|e| e.as_str()).map(str::to_string))
        .unwrap_or_else(|| format!("Máy chủ trả lỗi HTTP {status}"));
    (status, message)
}

fn extract_admin_cookie(headers: &reqwest::header::HeaderMap) -> Option<String> {
    for value in headers.get_all(reqwest::header::SET_COOKIE).iter() {
        let Ok(text) = value.to_str() else { continue };
        for part in text.split(';') {
            let part = part.trim();
            if let Some(rest) = part.strip_prefix("zm_admin=") {
                if !rest.is_empty() {
                    return Some(rest.to_string());
                }
            }
        }
    }
    None
}

async fn fetch_state_with(
    client: &reqwest::Client,
    base: &str,
    token: &str,
) -> Result<Value, String> {
    let resp = send_retry(|| {
        client
            .get(format!("{base}/api/state"))
            .header("Cookie", format!("zm_admin={token}"))
    })
    .await
    .map_err(net_err)?;
    if resp.status().is_success() {
        return resp
            .json::<Value>()
            .await
            .map_err(|e| format!("Phản hồi máy chủ không hợp lệ: {e}"));
    }
    let (status, message) = read_error(resp).await;
    if status == 401 && message == "unauthorized" {
        return Err("unauthorized".into());
    }
    Err(message)
}

fn save_session(dir: &Path, server: &str, token: &str) {
    let _ = write_json_file(
        &dir.join("session.json"),
        &json!({ "server": server, "token": token }),
    );
}

fn read_session(dir: &Path) -> Option<(String, String)> {
    let value = read_json_file(&dir.join("session.json"))?;
    let server = value.get("server")?.as_str()?.to_string();
    let token = value.get("token")?.as_str()?.to_string();
    if server.is_empty() || token.is_empty() {
        return None;
    }
    Some((server, token))
}

/* -------------------------------------------------------------------------- */
/* Cửa sổ: thanh tiêu đề tự vẽ                                                */
/* -------------------------------------------------------------------------- */

#[tauri::command]
fn ui_ready(app: AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.show();
        let _ = window.set_focus();
    }
}

#[tauri::command]
fn win_minimize(window: WebviewWindow) -> Result<(), String> {
    window.minimize().map_err(|e| e.to_string())
}

#[tauri::command]
fn win_toggle_maximize(window: WebviewWindow) -> Result<bool, String> {
    let maximized = window.is_maximized().map_err(|e| e.to_string())?;
    if maximized {
        window.unmaximize().map_err(|e| e.to_string())?;
    } else {
        window.maximize().map_err(|e| e.to_string())?;
    }
    window.is_maximized().map_err(|e| e.to_string())
}

#[tauri::command]
fn win_is_maximized(window: WebviewWindow) -> bool {
    window.is_maximized().unwrap_or(false)
}

#[tauri::command]
fn win_start_drag(window: WebviewWindow) -> Result<(), String> {
    window.start_dragging().map_err(|e| e.to_string())
}

#[tauri::command]
fn quit_app(app: AppHandle) {
    app.exit(0);
}

#[tauri::command]
fn get_app_info() -> Value {
    json!({ "version": APP_VERSION })
}

/* -------------------------------------------------------------------------- */
/* Bộ nhớ tạm                                                                  */
/* -------------------------------------------------------------------------- */

#[cfg(windows)]
fn clipboard_set(text: &str) -> Result<(), String> {
    use std::ptr;
    use windows_sys::Win32::Foundation::HANDLE;
    use windows_sys::Win32::System::DataExchange::{
        CloseClipboard, EmptyClipboard, OpenClipboard, SetClipboardData,
    };
    use windows_sys::Win32::System::Memory::{GlobalAlloc, GlobalLock, GlobalUnlock, GMEM_MOVEABLE};

    const CF_UNICODETEXT: u32 = 13;
    unsafe {
        if OpenClipboard(ptr::null_mut()) == 0 {
            return Err("Không mở được bộ nhớ tạm của hệ thống.".into());
        }
        let _ = EmptyClipboard();
        let wide: Vec<u16> = text.encode_utf16().chain(std::iter::once(0)).collect();
        let bytes = wide.len() * std::mem::size_of::<u16>();
        let handle = GlobalAlloc(GMEM_MOVEABLE, bytes);
        if handle.is_null() {
            CloseClipboard();
            return Err("Không cấp được bộ nhớ tạm.".into());
        }
        let dst = GlobalLock(handle) as *mut u16;
        if dst.is_null() {
            CloseClipboard();
            return Err("Không ghi được bộ nhớ tạm.".into());
        }
        std::ptr::copy_nonoverlapping(wide.as_ptr(), dst, wide.len());
        GlobalUnlock(handle);
        let ok = SetClipboardData(CF_UNICODETEXT, handle as HANDLE);
        CloseClipboard();
        if ok.is_null() {
            return Err("Không đặt được nội dung vào bộ nhớ tạm.".into());
        }
        Ok(())
    }
}

#[cfg(not(windows))]
fn clipboard_set(_text: &str) -> Result<(), String> {
    Err("Bộ nhớ tạm chỉ hỗ trợ trên Windows.".into())
}

#[tauri::command]
fn copy_text(text: String) -> Result<Value, String> {
    clipboard_set(&text)?;
    Ok(json!({ "ok": true }))
}

/* -------------------------------------------------------------------------- */
/* Cài đặt                                                                     */
/* -------------------------------------------------------------------------- */

#[tauri::command]
fn load_settings(store: tauri::State<'_, Store>) -> Value {
    let settings = store
        .settings
        .lock()
        .map(|s| s.clone())
        .unwrap_or_default();
    serde_json::to_value(settings).unwrap_or_else(|_| json!({}))
}

#[tauri::command]
fn save_settings(store: tauri::State<'_, Store>, settings: Value) -> Result<Value, String> {
    let current = store
        .settings
        .lock()
        .map(|s| s.clone())
        .unwrap_or_default();
    let mut base = serde_json::to_value(&current).map_err(|e| e.to_string())?;
    if let (Some(base_obj), Some(patch)) = (base.as_object_mut(), settings.as_object()) {
        for (key, value) in patch {
            base_obj.insert(key.clone(), value.clone());
        }
    }
    let mut next: Settings =
        serde_json::from_value(base).map_err(|e| format!("Cài đặt không hợp lệ: {e}"))?;
    if let Ok(normalized) = normalize_server(&next.server) {
        next.server = normalized;
    } else {
        next.server = current.server.clone();
    }
    if !matches!(next.refresh_sec, 0 | 3 | 5 | 10) {
        next.refresh_sec = 3;
    }
    if next.pinned.len() > 200 {
        next.pinned.truncate(200);
    }
    if let Ok(mut guard) = store.settings.lock() {
        *guard = next.clone();
    }
    store.save_settings_file(&next);
    if !next.remember {
        let _ = fs::remove_file(store.dir.join("session.json"));
    }
    Ok(serde_json::to_value(&next).unwrap_or_else(|_| json!({})))
}

/* -------------------------------------------------------------------------- */
/* Đăng nhập / phiên                                                           */
/* -------------------------------------------------------------------------- */

#[tauri::command]
async fn login(
    store: tauri::State<'_, Store>,
    server: String,
    password: String,
    remember: bool,
    accept_self_signed: bool,
) -> Result<Value, String> {
    let base = normalize_server(&server)?;
    if password.is_empty() {
        return Err("Vui lòng nhập mật khẩu quản trị.".into());
    }
    let client = store.client(accept_self_signed);
    let resp = send_retry(|| {
        client
            .post(format!("{base}/api/login"))
            .json(&json!({ "password": password }))
    })
    .await
    .map_err(net_err)?;
    if !resp.status().is_success() {
        let (status, message) = read_error(resp).await;
        if status == 401 && message == "unauthorized" {
            return Err("Sai mật khẩu quản trị.".into());
        }
        if status == 429 {
            return Err(message);
        }
        return Err(message);
    }
    let token = extract_admin_cookie(resp.headers())
        .ok_or_else(|| "Máy chủ không trả về phiên đăng nhập.".to_string())?;
    let state = fetch_state_with(&client, &base, &token).await?;
    store.set_auth(&base, &token);

    let snapshot = {
        let mut guard = store
            .settings
            .lock()
            .map_err(|_| "không đọc được cài đặt".to_string())?;
        guard.server = base.clone();
        guard.accept_self_signed = accept_self_signed;
        guard.remember = remember;
        guard.clone()
    };
    store.save_settings_file(&snapshot);
    if remember {
        save_session(&store.dir, &base, &token);
    } else {
        let _ = fs::remove_file(store.dir.join("session.json"));
    }
    Ok(json!({ "ok": true, "server": base, "state": state }))
}

#[tauri::command]
async fn restore_session(store: tauri::State<'_, Store>) -> Result<Value, String> {
    let Some((server, token)) = read_session(&store.dir) else {
        return Ok(json!({ "authenticated": false }));
    };
    let client = store.client(store.accept_self_signed());
    match fetch_state_with(&client, &server, &token).await {
        Ok(state) => {
            store.set_auth(&server, &token);
            Ok(json!({ "authenticated": true, "server": server, "state": state }))
        }
        Err(err) if err == "unauthorized" => {
            store.clear_auth();
            Ok(json!({ "authenticated": false }))
        }
        Err(err) => Ok(json!({ "authenticated": false, "error": err })),
    }
}

#[tauri::command]
async fn logout(store: tauri::State<'_, Store>) -> Result<Value, String> {
    if let Some((server, token)) = store.auth() {
        let client = store.client(store.accept_self_signed());
        let _ = client
            .post(format!("{server}/api/logout"))
            .header("Cookie", format!("zm_admin={token}"))
            .timeout(Duration::from_secs(5))
            .send()
            .await;
    }
    store.clear_auth();
    Ok(json!({ "ok": true }))
}

/* -------------------------------------------------------------------------- */
/* Dữ liệu proxy                                                               */
/* -------------------------------------------------------------------------- */

#[tauri::command]
async fn fetch_state(store: tauri::State<'_, Store>) -> Result<Value, String> {
    let (server, token) = store.auth().ok_or_else(|| "unauthorized".to_string())?;
    let client = store.client(store.accept_self_signed());
    match fetch_state_with(&client, &server, &token).await {
        Err(err) if err == "unauthorized" => {
            store.clear_auth();
            Err(err)
        }
        other => other,
    }
}

#[tauri::command]
async fn fetch_activity(store: tauri::State<'_, Store>) -> Result<Value, String> {
    let (server, token) = store.auth().ok_or_else(|| "unauthorized".to_string())?;
    let client = store.client(store.accept_self_signed());
    let resp = send_retry(|| {
        client
            .get(format!("{server}/api/activity"))
            .header("Cookie", format!("zm_admin={token}"))
    })
    .await
    .map_err(net_err)?;
    if resp.status().is_success() {
        let value: Value = resp
            .json()
            .await
            .map_err(|e| format!("Phản hồi máy chủ không hợp lệ: {e}"))?;
        return Ok(value.get("activities").cloned().unwrap_or_else(|| json!([])));
    }
    let (status, message) = read_error(resp).await;
    if status == 401 && message == "unauthorized" {
        store.clear_auth();
        return Err("unauthorized".into());
    }
    Err(message)
}

#[derive(Deserialize, Serialize)]
struct SlotChange {
    name: String,
    server: String,
}

#[tauri::command]
async fn change_slots(
    store: tauri::State<'_, Store>,
    items: Vec<SlotChange>,
) -> Result<Value, String> {
    if items.is_empty() {
        return Ok(json!({ "ok": true }));
    }
    if items.len() > 64 {
        return Err("Quá nhiều proxy trong một thao tác.".into());
    }
    let (base, token) = store.auth().ok_or_else(|| "unauthorized".to_string())?;
    let client = store.client(store.accept_self_signed());
    // Gửi nguyên lô để máy chủ kiểm tra trùng endpoint trên toàn bộ tập thay đổi
    // (đổi chỗ 2 proxy cho nhau vẫn hợp lệ, nhưng 2 proxy cùng một endpoint thì bị từ chối).
    let resp = send_retry(|| {
        client
            .post(format!("{base}/api/slots"))
            .header("Cookie", format!("zm_admin={token}"))
            .header("X-Zimi-Admin", "1")
            .json(&json!({ "items": items }))
    })
    .await
    .map_err(net_err)?;
    if resp.status().is_success() {
        return Ok(json!({ "ok": true }));
    }
    let (status, message) = read_error(resp).await;
    if status == 401 && message == "unauthorized" {
        store.clear_auth();
        return Err("unauthorized".into());
    }
    Err(message)
}

#[tauri::command]
async fn refresh_catalog(store: tauri::State<'_, Store>, full: Option<bool>) -> Result<Value, String> {
    let (base, token) = store.auth().ok_or_else(|| "unauthorized".to_string())?;
    let client = store.client(store.accept_self_signed());
    let full = full.unwrap_or(true);
    let resp = send_retry(|| {
        client
            .post(format!("{base}/api/catalog/refresh"))
            .header("Cookie", format!("zm_admin={token}"))
            .header("X-Zimi-Admin", "1")
            .timeout(Duration::from_secs(20))
            .json(&json!({ "full": full }))
    })
    .await
    .map_err(net_err)?;
    if !resp.status().is_success() {
        let (status, message) = read_error(resp).await;
        if status == 401 && message == "unauthorized" {
            store.clear_auth();
            return Err("unauthorized".into());
        }
        return Err(message);
    }
    resp.json::<Value>()
        .await
        .map_err(|e| format!("Phản hồi máy chủ không hợp lệ: {e}"))
}

#[tauri::command]
async fn probe_slots(store: tauri::State<'_, Store>, names: Vec<String>) -> Result<Value, String> {
    let (base, token) = store.auth().ok_or_else(|| "unauthorized".to_string())?;
    let client = store.client(store.accept_self_signed());
    let resp = send_retry(|| {
        client
            .post(format!("{base}/api/probe"))
            .header("Cookie", format!("zm_admin={token}"))
            .header("X-Zimi-Admin", "1")
            .timeout(Duration::from_secs(30))
            .json(&json!({ "names": names }))
    })
    .await
    .map_err(net_err)?;
    if !resp.status().is_success() {
        let (status, message) = read_error(resp).await;
        if status == 401 && message == "unauthorized" {
            store.clear_auth();
            return Err("unauthorized".into());
        }
        return Err(message);
    }
    resp.json::<Value>()
        .await
        .map_err(|e| format!("Phản hồi máy chủ không hợp lệ: {e}"))
}

#[tauri::command]
async fn change_password(
    store: tauri::State<'_, Store>,
    current: String,
    new_password: String,
) -> Result<Value, String> {
    if new_password.len() < 4 {
        return Err("Mật khẩu mới cần ít nhất 4 ký tự.".into());
    }
    if new_password.len() > 128 {
        return Err("Mật khẩu mới tối đa 128 ký tự.".into());
    }
    let (base, token) = store.auth().ok_or_else(|| "unauthorized".to_string())?;
    let client = store.client(store.accept_self_signed());
    let resp = send_retry(|| {
        client
            .post(format!("{base}/api/password"))
            .header("Cookie", format!("zm_admin={token}"))
            .header("X-Zimi-Admin", "1")
            .json(&json!({ "current": current, "new": new_password }))
    })
    .await
    .map_err(net_err)?;
    if resp.status().is_success() {
        return Ok(json!({ "ok": true }));
    }
    let (status, message) = read_error(resp).await;
    if status == 401 && message == "unauthorized" {
        store.clear_auth();
        return Err("unauthorized".into());
    }
    Err(message)
}

#[tauri::command]
async fn test_server(
    store: tauri::State<'_, Store>,
    server: String,
    accept_self_signed: bool,
) -> Result<Value, String> {
    let base = normalize_server(&server)?;
    let client = store.client(accept_self_signed);
    let started = Instant::now();
    let resp = send_retry(|| client.get(format!("{base}/api/ping")))
        .await
        .map_err(net_err)?;
    let ms = started.elapsed().as_millis() as u64;
    if !resp.status().is_success() {
        let (_, message) = read_error(resp).await;
        return Err(message);
    }
    let info: Value = resp.json().await.unwrap_or_else(|_| json!({}));
    Ok(json!({ "ok": true, "ms": ms.max(1), "info": info, "server": base }))
}

fn main() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            ui_ready,
            win_minimize,
            win_toggle_maximize,
            win_is_maximized,
            win_start_drag,
            quit_app,
            get_app_info,
            copy_text,
            load_settings,
            save_settings,
            login,
            restore_session,
            logout,
            fetch_state,
            fetch_activity,
            change_slots,
            refresh_catalog,
            probe_slots,
            change_password,
            test_server
        ])
        .setup(|app| {
            let dir = app
                .path()
                .app_config_dir()
                .unwrap_or_else(|_| std::env::temp_dir().join("com.zimi.zimiproxy.manager"));
            app.manage(Store::new(dir));

            // Nếu giao diện chưa kịp gọi `ui_ready`, vẫn hiện cửa sổ sau 2,5 giây.
            let handle = app.handle().clone();
            std::thread::spawn(move || {
                std::thread::sleep(Duration::from_millis(2500));
                if let Some(window) = handle.get_webview_window("main") {
                    if !window.is_visible().unwrap_or(true) {
                        let _ = window.show();
                    }
                }
            });
            Ok(())
        })
        .run(tauri::generate_context!())
        .expect("không khởi động được ZimiProxy Manager");
}
