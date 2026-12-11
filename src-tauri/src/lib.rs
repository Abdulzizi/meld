mod commands;
mod core;
mod dto;
mod engine;
mod local;
mod provision;

use tauri::Manager;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_audio_recorder::init())
        .plugin(tauri_plugin_notification::init())
        .setup(|app| {
            let data_dir = app.path().app_data_dir()?;
            app.manage(core::AppState::new(data_dir.clone()));
            app.manage(local::LocalState::new(data_dir));
            local::spawn_event_worker(app.handle());
            if let Err(err) = engine::start(app.handle()) {
                eprintln!("engine start failed: {err}");
            }
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::ping,
            commands::login,
            commands::local::logout,
            commands::local::set_app_foreground,
            commands::local::restore_session,
            commands::local::rooms_snapshot,
            commands::local::open_room,
            commands::local::open_thread,
            commands::local::close_thread,
            commands::local::paginate_thread_back,
            commands::local::send_thread_text,
            commands::local::get_room_capabilities,
            commands::local::paginate_back,
            commands::local::send_text,
            commands::local::send_reaction,
            commands::local::edit_message,
            commands::local::delete_message,
            commands::local::fetch_media,
            commands::local::send_media,
            commands::local::prepare_voice_recording,
            commands::local::discard_voice_note,
            commands::local::send_voice_note,
            commands::local::mark_read,
            commands::local::set_typing,
            commands::local::retry_send,
            commands::local::cancel_send,
            commands::local::set_room_pinned,
            commands::local::set_room_archived,
            commands::local::set_room_muted,
            commands::local::search_messages,
            commands::local::telegram_channel_opt_in,
            commands::local::telegram_sync_chats,
            commands::local::get_folders,
            commands::local::save_folders,
            commands::provision_whoami,
            commands::provision_flows,
            commands::provision_logins,
            commands::provision_start,
            commands::provision_step,
            commands::provision_cancel,
            commands::provision_logout,
            commands::engine_command,
            commands::engine_accounts,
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
