#[tauri::command]
fn ping() -> &'static str {
    "ok"
}

#[allow(dead_code)]
fn _sdk_types_check(_: Option<matrix_sdk::Client>, _: Option<matrix_sdk_ui::sync_service::SyncService>) {}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![ping])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
