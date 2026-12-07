mod commands;
mod core;
mod dto;

use tauri::Manager;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .setup(|app| {
            let data_dir = app.path().app_data_dir()?;
            app.manage(core::AppState::new(data_dir));
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::ping,
            commands::login,
            commands::logout,
            commands::restore_session,
            commands::rooms_snapshot,
        ])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
