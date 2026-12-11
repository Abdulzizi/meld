use std::ffi::{c_char, c_int, CStr, CString};
use std::sync::OnceLock;

use tauri::{AppHandle, Emitter, Manager};

type EventCallback = extern "C" fn(*const c_char);

unsafe extern "C" {
    fn meld_engine_start(config_json: *const c_char, cb: EventCallback) -> c_int;
    fn meld_engine_command(command_json: *const c_char) -> c_int;
    fn meld_engine_stop();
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
        let _ = app.emit("engine_event", value);
    }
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
        Err(format!("meld_engine_start failed with code {rc}"))
    }
}

pub fn command(cmd: serde_json::Value) -> Result<(), String> {
    let json = serde_json::to_string(&cmd).map_err(|e| e.to_string())?;
    let c_cmd = CString::new(json).map_err(|e| e.to_string())?;
    let rc = unsafe { meld_engine_command(c_cmd.as_ptr()) };
    if rc == 0 {
        Ok(())
    } else {
        Err(format!("meld_engine_command failed with code {rc}"))
    }
}

pub fn stop() {
    unsafe {
        meld_engine_stop();
    }
}
