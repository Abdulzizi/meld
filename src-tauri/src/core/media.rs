use std::path::{Path, PathBuf};

use matrix_sdk::{
    media::{MediaFormat, MediaRequestParameters, MediaThumbnailSettings},
    ruma::{
        api::client::media::get_content_thumbnail::v3::Method,
        events::room::MediaSource,
        OwnedMxcUri, UInt,
    },
    Client,
};

pub const MAX_UPLOAD_BYTES: usize = 24 * 1024 * 1024;

pub fn media_cache_dir(data_dir: &Path) -> PathBuf {
    data_dir.join("media_cache")
}

pub fn encode_source(source: &MediaSource) -> Option<String> {
    match source {
        MediaSource::Plain(uri) => {
            let text = uri.as_str().trim();
            if text.is_empty() {
                None
            } else {
                Some(text.to_owned())
            }
        }
        MediaSource::Encrypted(_) => serde_json::to_string(source).ok(),
    }
}

pub fn decode_source(raw: &str) -> Result<MediaSource, String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Err("missing media source".to_owned());
    }
    if trimmed.starts_with("mxc://") {
        let uri = OwnedMxcUri::from(trimmed);
        if !uri.is_valid() {
            return Err("invalid mxc uri".to_owned());
        }
        return Ok(MediaSource::Plain(uri));
    }
    serde_json::from_str::<MediaSource>(trimmed).map_err(|e| format!("invalid media source: {e}"))
}

fn fnv1a_64(seed: u64, bytes: &[u8]) -> u64 {
    let mut hash = seed;
    for &b in bytes {
        hash ^= u64::from(b);
        hash = hash.wrapping_mul(1099511628211);
    }
    hash
}

fn cache_filename(source_raw: &str, mode: &str, width: u32, height: u32, crop: bool) -> String {
    let key = format!("{mode}:{width}x{height}:{crop}:{source_raw}");
    let bytes = key.as_bytes();
    let hi = fnv1a_64(0xcbf29ce484222325, bytes);
    let lo = fnv1a_64(0x84222325cbf29ce4, &bytes.iter().copied().rev().collect::<Vec<u8>>());
    format!("{hi:016x}{lo:016x}.bin")
}

pub async fn fetch_media_bytes(
    client: &Client,
    data_dir: &Path,
    source_raw: &str,
    mode: &str,
    width: Option<u32>,
    height: Option<u32>,
    crop: bool,
) -> Result<Vec<u8>, String> {
    let w = width.unwrap_or(640).clamp(32, 2048);
    let h = height.unwrap_or(640).clamp(32, 2048);
    let is_thumb = mode == "thumbnail";
    let cache_dir = media_cache_dir(data_dir);
    let file_path = cache_dir.join(cache_filename(
        source_raw.trim(),
        if is_thumb { "thumb" } else { "file" },
        if is_thumb { w } else { 0 },
        if is_thumb { h } else { 0 },
        is_thumb && crop,
    ));

    if let Ok(cached) = tokio::fs::read(&file_path).await
        && !cached.is_empty()
    {
        return Ok(cached);
    }

    let source = decode_source(source_raw)?;
    let bytes = if is_thumb {
        let thumb_req = MediaRequestParameters {
            source: source.clone(),
            format: MediaFormat::Thumbnail(MediaThumbnailSettings {
                method: if crop { Method::Crop } else { Method::Scale },
                width: UInt::from(w),
                height: UInt::from(h),
                animated: true,
            }),
        };
        match client.media().get_media_content(&thumb_req, true).await {
            Ok(data) if !data.is_empty() => data,
            _ => {
                let full_req = MediaRequestParameters {
                    source,
                    format: MediaFormat::File,
                };
                client
                    .media()
                    .get_media_content(&full_req, true)
                    .await
                    .map_err(|e| e.to_string())?
            }
        }
    } else {
        let full_req = MediaRequestParameters {
            source,
            format: MediaFormat::File,
        };
        client
            .media()
            .get_media_content(&full_req, true)
            .await
            .map_err(|e| e.to_string())?
    };

    if !bytes.is_empty() && tokio::fs::create_dir_all(&cache_dir).await.is_ok() {
        let tmp_path = file_path.with_extension("tmp");
        if tokio::fs::write(&tmp_path, &bytes).await.is_ok() {
            let _ = tokio::fs::rename(&tmp_path, &file_path).await;
        }
    }

    Ok(bytes)
}

fn hex_val(b: u8) -> Option<u8> {
    match b {
        b'0'..=b'9' => Some(b - b'0'),
        b'a'..=b'f' => Some(b - b'a' + 10),
        b'A'..=b'F' => Some(b - b'A' + 10),
        _ => None,
    }
}

pub fn percent_decode(input: &str) -> String {
    let raw = input.as_bytes();
    let mut out = Vec::with_capacity(raw.len());
    let mut i = 0;
    while i < raw.len() {
        if raw[i] == b'%'
            && i + 2 < raw.len()
            && let (Some(hi), Some(lo)) = (hex_val(raw[i + 1]), hex_val(raw[i + 2]))
        {
            out.push((hi << 4) | lo);
            i += 3;
            continue;
        }
        out.push(raw[i]);
        i += 1;
    }
    String::from_utf8_lossy(&out).into_owned()
}
