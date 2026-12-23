mod commands;
mod diagnostics;
mod dto;
mod engine;
mod local;
mod voice;

use tauri::{
    menu::{MenuBuilder, MenuItemBuilder},
    tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent},
    Manager, RunEvent, WindowEvent,
};
use tauri_plugin_autostart::MacosLauncher;

fn show_main_window(app: &tauri::AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

pub fn update_unread_badge(app: &tauri::AppHandle, rooms: &[dto::RoomSummary]) {
    let total: u64 = rooms
        .iter()
        .filter(|r| !r.is_muted && !r.is_archived)
        .map(|r| r.unread_count)
        .sum();
    if let Some(window) = app.get_webview_window("main") {
        let count = (total > 0).then_some(total.min(i64::MAX as u64) as i64);
        let _ = window.set_badge_count(count);
    }
    if let Some(tray) = app.tray_by_id("main-tray") {
        let title = if total > 0 {
            Some(total.to_string())
        } else {
            None::<String>
        };
        let _ = tray.set_title(title);
        let tooltip = if total > 0 {
            format!("Meld: {total} unread")
        } else {
            "Meld".to_owned()
        };
        let _ = tray.set_tooltip(Some(tooltip));
    }
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_audio_recorder::init())
        .plugin(tauri_plugin_autostart::init(MacosLauncher::LaunchAgent, None))
        .plugin(tauri_plugin_notification::init())
        .setup(|app| {
            let data_dir = app.path().app_data_dir()?;
            let _ = local::ensure_private_dir(&data_dir);
            app.manage(local::LocalState::new(data_dir.clone()));
            if let Err(err) = local::migrate_legacy_data_dir(&data_dir, "org.meld.android") {
                let state = app.state::<local::LocalState>();
                state.set_startup_error(format!(
                    "Could not move your data from the old Meld folder: {err}"
                ));
                return Ok(());
            }
            local::spawn_event_worker(app.handle());
            if let Err(err) = engine::start(app.handle()) {
                eprintln!("engine start failed: {err}");
                let state = app.state::<local::LocalState>();
                state.set_startup_error(err);
            }
            let icon = app
                .default_window_icon()
                .cloned()
                .ok_or("missing window icon")?;
            let show = MenuItemBuilder::with_id("show", "Show Meld").build(app)?;
            let quit = MenuItemBuilder::with_id("quit", "Quit Meld").build(app)?;
            let menu = MenuBuilder::new(app).item(&show).item(&quit).build()?;
            TrayIconBuilder::with_id("main-tray")
                .icon(icon)
                .menu(&menu)
                .show_menu_on_left_click(false)
                .on_menu_event(|app, event| match event.id().as_ref() {
                    "show" => show_main_window(app),
                    "quit" => app.exit(0),
                    _ => {}
                })
                .on_tray_icon_event(|tray, event| {
                    if let TrayIconEvent::Click {
                        button: MouseButton::Left,
                        button_state: MouseButtonState::Up,
                        ..
                    } = event
                    {
                        show_main_window(tray.app_handle());
                    }
                })
                .build(app)?;
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::ping,
            commands::logout,
            commands::set_app_foreground,
            commands::open_external,
            commands::restore_session,
            commands::rooms_snapshot,
            commands::open_room,
            commands::open_room_around,
            commands::peek_room,
            commands::paginate_back,
            commands::send_text,
            commands::get_chat_members,
            commands::send_reaction,
            commands::edit_message,
            commands::delete_message,
            commands::fetch_media,
            commands::save_media,
            commands::reveal_in_finder,
            commands::cache_info,
            commands::clear_media_cache,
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
            commands::get_folders,
            commands::save_folders,
            commands::engine_command,
            commands::chat_media,
            commands::forward_message,
            commands::engine_accounts,
            commands::set_wa_account_label,
            commands::startup_error,
            commands::export_diagnostics,
            commands::autostart_enabled,
            commands::set_autostart,
        ])
        .build(tauri::generate_context!())
        .expect("error while building tauri application")
        .run(|app, event| match event {
            RunEvent::Exit => engine::stop(),
            RunEvent::WindowEvent {
                label,
                event: WindowEvent::CloseRequested { api, .. },
                ..
            } if label == "main" => {
                api.prevent_close();
                if let Some(window) = app.get_webview_window("main") {
                    let _ = window.hide();
                }
            }
            #[cfg(target_os = "macos")]
            RunEvent::Reopen { .. } => show_main_window(app),
            _ => {}
        });
}
