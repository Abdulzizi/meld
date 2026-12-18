use std::ffi::{c_char, c_int, CStr, CString};
use std::sync::OnceLock;

use tauri::{AppHandle, Emitter, Manager};

type EventCallback = extern "C" fn(*const c_char);

unsafe extern "C" {
    fn meld_engine_start(config_json: *const c_char, cb: EventCallback) -> c_int;
    fn meld_engine_command(command_json: *const c_char) -> *mut c_char;
    fn meld_engine_query(query_json: *const c_char) -> *mut c_char;
    fn meld_engine_free(p: *mut c_char);
    fn meld_engine_last_error() -> *mut c_char;
    fn meld_engine_stop();
}

struct EnginePtr(*mut c_char);

impl Drop for EnginePtr {
    fn drop(&mut self) {
        if !self.0.is_null() {
            unsafe {
                meld_engine_free(self.0);
            }
        }
    }
}

static APP_HANDLE: OnceLock<AppHandle> = OnceLock::new();

extern "C" fn on_event(json: *const c_char) {
    if json.is_null() {
        return;
    }
    let raw = unsafe { CStr::from_ptr(json) }.to_string_lossy().into_owned();
    let Ok(value) = serde_json::from_str::<serde_json::Value>(&raw) else {
        return;
    };
    if let Some(app) = APP_HANDLE.get() {
        let _ = app.emit("engine_event", value.clone());
    }
    crate::local::handle_raw_event(value);
}

pub fn start(app: &AppHandle) -> Result<(), String> {
    let _ = APP_HANDLE.set(app.clone());
    let data_dir = app
        .path()
        .app_data_dir()
        .map_err(|e| e.to_string())?
        .join("engine");
    std::fs::create_dir_all(&data_dir).map_err(|e| e.to_string())?;
    let tg_api_id = option_env!("MELD_TG_API_ID")
        .and_then(|v| v.parse::<i64>().ok())
        .unwrap_or(0);
    let tg_api_hash = option_env!("MELD_TG_API_HASH").unwrap_or("");
    let config = serde_json::json!({
        "data_dir": data_dir.to_string_lossy(),
        "tg_api_id": tg_api_id,
        "tg_api_hash": tg_api_hash,
    });
    let c_config = CString::new(config.to_string()).map_err(|e| e.to_string())?;
    let rc = unsafe { meld_engine_start(c_config.as_ptr(), on_event) };
    if rc == 0 {
        Ok(())
    } else {
        let detail = unsafe {
            let ptr = meld_engine_last_error();
            if ptr.is_null() {
                String::new()
            } else {
                let guard = EnginePtr(ptr);
                CStr::from_ptr(guard.0).to_string_lossy().into_owned()
            }
        };
        if detail.trim().is_empty() {
            Err(format!("meld_engine_start failed with code {rc}"))
        } else {
            Err(detail)
        }
    }
}

pub fn command(cmd: serde_json::Value) -> Result<(), String> {
    let json = serde_json::to_string(&cmd).map_err(|e| e.to_string())?;
    let c_cmd = CString::new(json).map_err(|e| e.to_string())?;
    let ptr = unsafe { meld_engine_command(c_cmd.as_ptr()) };
    if ptr.is_null() {
        return Ok(());
    }
    let guard = EnginePtr(ptr);
    Err(unsafe { CStr::from_ptr(guard.0) }
        .to_string_lossy()
        .into_owned())
}

#[tauri::command]
pub async fn command_async(command: serde_json::Value) -> Result<(), String> {
    tokio::task::spawn_blocking(move || self::command(command))
        .await
        .map_err(|e| format!("engine command task failed: {e}"))?
}

pub fn query(q: serde_json::Value) -> Result<serde_json::Value, String> {
    let json = serde_json::to_string(&q).map_err(|e| e.to_string())?;
    let c_query = CString::new(json).map_err(|e| e.to_string())?;
    let ptr = unsafe { meld_engine_query(c_query.as_ptr()) };
    if ptr.is_null() {
        return Err("meld_engine_query returned null".to_owned());
    }
    let guard = EnginePtr(ptr);
    let raw = unsafe { CStr::from_ptr(guard.0) }
        .to_string_lossy()
        .into_owned();
    drop(guard);
    let parsed: serde_json::Value =
        serde_json::from_str(&raw).map_err(|e| format!("invalid engine query response: {e}"))?;
    if parsed.get("ok").and_then(|v| v.as_bool()) == Some(true) {
        Ok(parsed
            .get("data")
            .cloned()
            .unwrap_or(serde_json::Value::Null))
    } else {
        let err = parsed
            .get("error")
            .and_then(|v| v.as_str())
            .unwrap_or("engine query failed")
            .to_owned();
        Err(err)
    }
}

pub async fn query_async(q: serde_json::Value) -> Result<serde_json::Value, String> {
    tokio::task::spawn_blocking(move || query(q))
        .await
        .map_err(|e| format!("engine query task failed: {e}"))?
}

pub fn stop() {
    unsafe {
        meld_engine_stop();
    }
}
