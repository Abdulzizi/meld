use std::{
    fs::File,
    io::{Read, Seek, SeekFrom},
    path::Path,
    time::{SystemTime, UNIX_EPOCH},
};

pub struct DiagnosticsInput {
    pub version: String,
    pub os: String,
    pub arch: String,
    pub data_dir: String,
    pub database_bytes: u64,
    pub log_bytes: u64,
    pub schema_version: i64,
    pub chats: i64,
    pub messages: i64,
    pub pending: i64,
    pub sync_state: String,
    pub accounts: String,
    pub last_error: Option<String>,
    pub log_tail: String,
}

pub fn human_bytes(bytes: u64) -> String {
    const KB: f64 = 1024.0;
    const MB: f64 = KB * 1024.0;
    const GB: f64 = MB * 1024.0;
    let value = bytes as f64;
    if value >= GB {
        format!("{:.1} GB", value / GB)
    } else if value >= MB {
        format!("{:.1} MB", value / MB)
    } else if value >= KB {
        format!("{:.1} KB", value / KB)
    } else {
        format!("{bytes} B")
    }
}

pub fn redact_sensitive(text: &str) -> String {
    redact_with_home(text, std::env::var("HOME").ok().as_deref())
}

fn redact_with_home(text: &str, home: Option<&str>) -> String {
    let text = match home {
        Some(home) if !home.is_empty() => text.replace(home, "~"),
        _ => text.to_owned(),
    };
    let mut digits_redacted = String::with_capacity(text.len());
    let mut run = String::new();
    for ch in text.chars() {
        if ch.is_ascii_digit() {
            run.push(ch);
            continue;
        }
        flush_digit_run(&mut digits_redacted, &mut run);
        digits_redacted.push(ch);
    }
    flush_digit_run(&mut digits_redacted, &mut run);
    redact_handles(&redact_emails(&digits_redacted))
}

fn is_email_local(ch: char) -> bool {
    ch.is_ascii_alphanumeric() || matches!(ch, '.' | '_' | '%' | '+' | '-')
}

fn is_domain_char(ch: char) -> bool {
    ch.is_ascii_alphanumeric() || matches!(ch, '.' | '-')
}

fn redact_emails(text: &str) -> String {
    let chars: Vec<char> = text.chars().collect();
    let mut out = String::with_capacity(text.len());
    let mut i = 0;
    while i < chars.len() {
        if is_email_local(chars[i]) {
            let start = i;
            while i < chars.len() && is_email_local(chars[i]) {
                i += 1;
            }
            if i < chars.len() && chars[i] == '@' {
                let dom_start = i + 1;
                let mut j = dom_start;
                while j < chars.len() && is_domain_char(chars[j]) {
                    j += 1;
                }
                let domain: String = chars[dom_start..j].iter().collect();
                if let Some((_, tld)) = domain.rsplit_once('.')
                    && !domain.starts_with('.')
                    && !domain.ends_with('.')
                    && tld.len() >= 2
                    && tld.chars().all(|c| c.is_ascii_alphabetic())
                {
                    out.push_str("<redacted-email>");
                    i = j;
                    continue;
                }
            }
            for &ch in &chars[start..i] {
                out.push(ch);
            }
            continue;
        }
        out.push(chars[i]);
        i += 1;
    }
    out
}

fn redact_handles(text: &str) -> String {
    let chars: Vec<char> = text.chars().collect();
    let mut out = String::with_capacity(text.len());
    let mut i = 0;
    while i < chars.len() {
        let prev_ok = i == 0
            || chars[i - 1].is_whitespace()
            || (chars[i - 1].is_ascii_punctuation() && !matches!(chars[i - 1], '.' | '_' | '-' | '+'));
        if chars[i] == '@' && prev_ok {
            let mut j = i + 1;
            while j < chars.len() && (chars[j].is_ascii_alphanumeric() || chars[j] == '_') {
                j += 1;
            }
            if j - (i + 1) >= 3 {
                out.push_str("@<redacted>");
                i = j;
                continue;
            }
        }
        out.push(chars[i]);
        i += 1;
    }
    out
}

fn flush_digit_run(out: &mut String, run: &mut String) {
    if run.len() >= 6 {
        out.push_str("<redacted>");
    } else {
        out.push_str(run);
    }
    run.clear();
}

pub fn format_diagnostics(input: &DiagnosticsInput) -> String {
    let mut out = String::new();
    out.push_str("Meld diagnostics\n");
    out.push_str(&format!("Version: {}\n", input.version));
    out.push_str(&format!("Platform: {} {}\n", input.os, input.arch));
    out.push_str(&format!(
        "Data directory: {}\n",
        redact_sensitive(&input.data_dir)
    ));
    out.push_str(&format!("Database: {}\n", human_bytes(input.database_bytes)));
    out.push_str(&format!("Logs: {}\n", human_bytes(input.log_bytes)));
    out.push_str(&format!("Schema version: {}\n", input.schema_version));
    out.push_str(&format!("Chats: {}\n", input.chats));
    out.push_str(&format!("Messages: {}\n", input.messages));
    out.push_str(&format!("Pending sends: {}\n", input.pending));
    out.push_str(&format!("Sync: {}\n", input.sync_state));
    out.push_str(&format!("Accounts: {}\n", input.accounts));
    out.push_str(&format!(
        "Last error: {}\n",
        redact_sensitive(input.last_error.as_deref().unwrap_or("none"))
    ));
    out.push_str("\nLog tail:\n");
    out.push_str(&redact_sensitive(&input.log_tail));
    if !input.log_tail.ends_with('\n') {
        out.push('\n');
    }
    out
}

pub fn read_log_tail(path: &Path, max_bytes: u64) -> String {
    let Ok(mut file) = File::open(path) else {
        return "(no log file yet)".to_owned();
    };
    let len = file.metadata().map(|meta| meta.len()).unwrap_or(0);
    let start = len.saturating_sub(max_bytes);
    let mut starts_mid_line = false;
    if start > 0 {
        let mut previous = [0u8; 1];
        starts_mid_line = file
            .seek(SeekFrom::Start(start - 1))
            .and_then(|_| file.read_exact(&mut previous))
            .map(|_| previous[0] != b'\n')
            .unwrap_or(false);
    }
    if file.seek(SeekFrom::Start(start)).is_err() {
        return "(log file unreadable)".to_owned();
    }
    let mut buf = Vec::new();
    if file.read_to_end(&mut buf).is_err() {
        return "(log file unreadable)".to_owned();
    }
    let text = String::from_utf8_lossy(&buf);
    let text = if starts_mid_line {
        match text.find('\n') {
            Some(idx) => &text[idx + 1..],
            None => "",
        }
    } else {
        text.as_ref()
    };
    text.to_owned()
}

pub fn utc_stamp(now: SystemTime) -> String {
    let secs = now.duration_since(UNIX_EPOCH).map(|d| d.as_secs()).unwrap_or(0);
    let days = (secs / 86_400) as i64;
    let rem = secs % 86_400;
    let (year, month, day) = civil_from_days(days);
    format!(
        "{year:04}-{month:02}-{day:02} {:02}.{:02}.{:02} UTC",
        rem / 3600,
        (rem % 3600) / 60,
        rem % 60
    )
}

fn civil_from_days(days: i64) -> (i64, u32, u32) {
    let z = days + 719_468;
    let era = if z >= 0 { z } else { z - 146_096 } / 146_097;
    let doe = (z - era * 146_097) as u64;
    let yoe = (doe - doe / 1460 + doe / 36_524 - doe / 146_096) / 365;
    let y = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let day = (doy - (153 * mp + 2) / 5 + 1) as u32;
    let month = if mp < 10 { mp + 3 } else { mp - 9 } as u32;
    (y + i64::from(month <= 2), month, day)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::time::Duration;

    fn sample() -> DiagnosticsInput {
        DiagnosticsInput {
            version: "0.1.0".to_owned(),
            os: "macos".to_owned(),
            arch: "aarch64".to_owned(),
            data_dir: "/tmp/meld".to_owned(),
            database_bytes: 1024 * 1024,
            log_bytes: 2048,
            schema_version: 1,
            chats: 12,
            messages: 345,
            pending: 1,
            sync_state: "running".to_owned(),
            accounts: "whatsapp wa1=connected; telegram=connected".to_owned(),
            last_error: None,
            log_tail: "INFO engine starting\n".to_owned(),
        }
    }

    #[test]
    fn redact_replaces_home_prefix() {
        let home = "/home/alice";
        let text = format!("{home}/Library/Meld 1234567");
        assert_eq!(
            redact_with_home(&text, Some(home)),
            "~/Library/Meld <redacted>"
        );
    }

    #[test]
    fn redact_without_home_keeps_text() {
        assert_eq!(redact_with_home("/a/b 12", None), "/a/b 12");
        assert_eq!(redact_with_home("/a/b 12", Some("")), "/a/b 12");
    }

    #[test]
    fn formats_every_section() {
        let text = format_diagnostics(&sample());
        for needle in [
            "Version: 0.1.0",
            "Platform: macos aarch64",
            "Database: 1.0 MB",
            "Logs: 2.0 KB",
            "Schema version: 1",
            "Chats: 12",
            "Messages: 345",
            "Pending sends: 1",
            "Sync: running",
            "Last error: none",
            "Log tail:",
        ] {
            assert!(text.contains(needle), "missing {needle:?} in {text}");
        }
    }

    #[test]
    fn reads_only_the_tail() {
        let dir = std::env::temp_dir().join(format!("meld-diag-test-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("meld.log");
        std::fs::write(&path, "old line\nnew line\n").unwrap();
        let tail = read_log_tail(&path, 9);
        assert_eq!(tail, "new line\n");
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn redacts_long_digit_runs() {
        assert_eq!(
            redact_sensitive("failed for 15551234567@s.whatsapp.net"),
            "failed for <redacted>@s.whatsapp.net"
        );
        assert_eq!(redact_sensitive("code 1 at 12:34"), "code 1 at 12:34");
        assert_eq!(redact_sensitive("id 123456"), "id <redacted>");
    }

    #[test]
    fn redacts_emails_and_handles() {
        assert_eq!(
            redact_sensitive("contact alice.smith@example.com or bob+1@sub.org"),
            "contact <redacted-email> or <redacted-email>"
        );
        assert_eq!(
            redact_sensitive("@alice_dev pinged @bob123!"),
            "@<redacted> pinged @<redacted>!"
        );
        assert_eq!(redact_sensitive("short @ab stays"), "short @ab stays");
    }

    #[test]
    fn stamps_utc_dates() {
        let stamp = utc_stamp(UNIX_EPOCH + Duration::from_secs(1_765_000_000));
        assert_eq!(stamp, "2025-12-06 05.46.40 UTC");
    }
}
