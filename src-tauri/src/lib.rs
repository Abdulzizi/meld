mod commands;
mod core;
mod dto;
mod engine;
mod provision;

use tauri::Manager;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_audio_recorder::init())
        .plugin(tauri_plugin_notification::init())
        .setup(|app| {
            let data_dir = app.path().app_data_dir()?;
            app.manage(core::AppState::new(data_dir));
            if let Err(err) = engine::start(app.handle()) {
                eprintln!("engine start failed: {err}");
            }
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::ping,
            commands::login,
            commands::logout,
            commands::set_app_foreground,
            commands::restore_session,
            commands::rooms_snapshot,
            commands::open_room,
            commands::open_thread,
            commands::close_thread,
            commands::paginate_thread_back,
            commands::send_thread_text,
            commands::get_room_capabilities,
            commands::paginate_back,
            commands::send_text,
            commands::send_reaction,
            commands::edit_message,
            commands::delete_message,
            commands::fetch_media,
            commands::send_media,
            commands::prepare_voice_recording,
            commands::discard_voice_note,
            commands::send_voice_note,
            commands::mark_read,
            commands::set_typing,
            commands::retry_send,
            commands::cancel_send,
            commands::set_room_pinned,
            commands::set_room_archived,
            commands::set_room_muted,
            commands::search_messages,
            commands::telegram_channel_opt_in,
            commands::telegram_sync_chats,
            commands::get_folders,
            commands::save_folders,
            commands::provision_whoami,
            commands::provision_flows,
            commands::provision_logins,
            commands::provision_start,
            commands::provision_step,
            commands::provision_cancel,
            commands::provision_logout,
            commands::engine_command,
        ])
        .build(tauri::generate_context!())
        .expect("error while building tauri application")
        .run(|app, event| match event {
            tauri::RunEvent::Resumed => {
                core::resume_sync(app);
            }
            tauri::RunEvent::Exit => {
                engine::stop();
            }
            _ => {}
        });
}
