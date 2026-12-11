use std::{
    fs::File,
    io::Cursor,
    path::Path,
    time::{SystemTime, UNIX_EPOCH},
};

use ogg::writing::{PacketWriteEndInfo, PacketWriter};
use rusty_opus::{Application, OpusEncoder, SignalType};
use symphonia::{
    core::{
        codecs::{audio::AudioDecoderOptions, CodecParameters},
        errors::Error as SymphoniaError,
        formats::{probe::Hint, FormatOptions, TrackType},
        io::MediaSourceStream,
        meta::MetadataOptions,
    },
    default::{get_codecs, get_probe},
};

pub const VOICE_MIME_STR: &str = "audio/ogg; codecs=opus";
const TARGET_SAMPLE_RATE: u32 = 48_000;
const OPUS_FRAME_SAMPLES: usize = 960;
const OPUS_PRE_SKIP: u16 = 312;
const OPUS_VOICE_BITRATE: i32 = 32_000;

pub struct EncodedVoiceNote {
    pub bytes: Vec<u8>,
    pub mime_type: mime::Mime,
    #[cfg_attr(not(test), allow(dead_code))]
    pub filename: String,
    pub duration_ms: u64,
    #[cfg_attr(not(test), allow(dead_code))]
    pub waveform: Option<Vec<f32>>,
}

fn decode_mono_f32(path: &Path) -> Result<(Vec<f32>, u32), String> {
    let file = File::open(path).map_err(|e| format!("could not open voice recording: {e}"))?;
    let mss = MediaSourceStream::new(Box::new(file), Default::default());

    let mut hint = Hint::new();
    if let Some(ext) = path.extension().and_then(|e| e.to_str()) {
        hint.with_extension(ext);
    }

    let mut format = get_probe()
        .probe(
            &hint,
            mss,
            FormatOptions::default(),
            MetadataOptions::default(),
        )
        .map_err(|e| format!("could not read voice recording format: {e}"))?;

    let track = format
        .default_track(TrackType::Audio)
        .ok_or_else(|| "no audio track in voice recording".to_owned())?;

    let track_id = track.id;
    let audio_params = match &track.codec_params {
        Some(CodecParameters::Audio(p)) => p.clone(),
        _ => return Err("voice recording track has no audio codec parameters".to_owned()),
    };
    let mut sample_rate = audio_params.sample_rate.unwrap_or(44_100);
    let mut decoder = get_codecs()
        .make_audio_decoder(&audio_params, &AudioDecoderOptions::default())
        .map_err(|e| format!("could not initialize audio decoder: {e}"))?;

    let mut mono = Vec::new();
    let mut interleaved: Vec<f32> = Vec::new();

    loop {
        let packet = match format.next_packet() {
            Ok(Some(p)) => p,
            Ok(None) => break,
            Err(SymphoniaError::IoError(err))
                if err.kind() == std::io::ErrorKind::UnexpectedEof =>
            {
                break;
            }
            Err(SymphoniaError::ResetRequired) => {
                decoder.reset();
                continue;
            }
            Err(e) => return Err(format!("could not read voice audio packet: {e}")),
        };

        if packet.track_id != track_id {
            continue;
        }

        let decoded = match decoder.decode(&packet) {
            Ok(d) => d,
            Err(SymphoniaError::DecodeError(_)) => continue,
            Err(SymphoniaError::IoError(err))
                if err.kind() == std::io::ErrorKind::UnexpectedEof =>
            {
                break;
            }
            Err(e) => return Err(format!("could not decode voice audio: {e}")),
        };

        let spec = decoded.spec();
        if spec.rate() > 0 {
            sample_rate = spec.rate();
        }
        let channels = spec.channels().count().max(1);
        if decoded.frames() == 0 {
            continue;
        }

        decoded.copy_to_vec_interleaved(&mut interleaved);

        if channels == 1 {
            mono.extend_from_slice(&interleaved);
        } else {
            let inv = 1.0f32 / channels as f32;
            for chunk in interleaved.chunks_exact(channels) {
                let sum: f32 = chunk.iter().copied().sum();
                mono.push(sum * inv);
            }
        }
    }

    if mono.is_empty() {
        return Err("voice recording contains no audio samples".to_owned());
    }

    Ok((mono, sample_rate))
}

fn resample_mono(input: &[f32], from_rate: u32, to_rate: u32) -> Vec<f32> {
    if from_rate == to_rate || input.len() < 2 {
        return input.to_vec();
    }
    let ratio = from_rate as f64 / to_rate as f64;
    let out_len = ((input.len() as f64) / ratio).round().max(1.0) as usize;
    let mut out = Vec::with_capacity(out_len);
    let last_idx = input.len() - 1;

    for i in 0..out_len {
        let pos = i as f64 * ratio;
        let idx = (pos as usize).min(last_idx);
        let next = (idx + 1).min(last_idx);
        let frac = (pos - idx as f64) as f32;
        let sample = input[idx] + (input[next] - input[idx]) * frac;
        out.push(sample.clamp(-1.0, 1.0));
    }

    out
}

fn extract_waveform(samples: &[f32], bars: usize) -> Option<Vec<f32>> {
    if samples.is_empty() || bars == 0 {
        return None;
    }
    let step = (samples.len() / 2400).max(1);
    let mut amps = Vec::with_capacity(samples.len() / step + 1);
    let mut i = 0;
    while i < samples.len() {
        amps.push(samples[i].abs().min(1.0));
        i += step;
    }
    if amps.is_empty() {
        return None;
    }
    let peak = amps.iter().copied().fold(0.0f32, f32::max).max(0.01);
    let mut out = Vec::with_capacity(bars);
    for idx in 0..bars {
        let start = idx * amps.len() / bars;
        let end = (((idx + 1) * amps.len()) / bars)
            .max(start + 1)
            .min(amps.len());
        let bucket = amps[start..end].iter().copied().fold(0.0f32, f32::max);
        out.push((bucket / peak).clamp(0.04, 1.0));
    }
    Some(out)
}

fn build_opus_head(input_sample_rate: u32) -> Vec<u8> {
    let mut head = Vec::with_capacity(19);
    head.extend_from_slice(b"OpusHead");
    head.push(1);
    head.push(1);
    head.extend_from_slice(&OPUS_PRE_SKIP.to_le_bytes());
    head.extend_from_slice(&input_sample_rate.to_le_bytes());
    head.extend_from_slice(&0i16.to_le_bytes());
    head.push(0);
    head
}

fn build_opus_tags() -> Vec<u8> {
    let vendor = b"Meld";
    let mut tags = Vec::with_capacity(16 + vendor.len());
    tags.extend_from_slice(b"OpusTags");
    tags.extend_from_slice(&(vendor.len() as u32).to_le_bytes());
    tags.extend_from_slice(vendor);
    tags.extend_from_slice(&0u32.to_le_bytes());
    tags
}

fn encode_ogg_opus(pcm_48k: &[f32], original_sample_rate: u32) -> Result<Vec<u8>, String> {
    let mut encoder = OpusEncoder::new(TARGET_SAMPLE_RATE as i32, 1, Application::Voip)
        .map_err(|e| format!("could not initialize Opus encoder: {e:?}"))?;
    encoder.bitrate_bps = OPUS_VOICE_BITRATE;
    encoder.signal_type = Some(SignalType::Voice);

    let serial = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| (d.as_nanos() & 0xFFFF_FFFF) as u32)
        .unwrap_or(0x4D45_4C44);

    let mut cursor = Cursor::new(Vec::new());
    let mut writer = PacketWriter::new(&mut cursor);

    writer
        .write_packet(
            build_opus_head(original_sample_rate),
            serial,
            PacketWriteEndInfo::EndPage,
            0,
        )
        .map_err(|e| format!("could not write OpusHead packet: {e}"))?;

    writer
        .write_packet(
            build_opus_tags(),
            serial,
            PacketWriteEndInfo::EndPage,
            0,
        )
        .map_err(|e| format!("could not write OpusTags packet: {e}"))?;

    let mut padded = Vec::with_capacity(pcm_48k.len() + OPUS_PRE_SKIP as usize + OPUS_FRAME_SAMPLES);
    padded.extend_from_slice(pcm_48k);
    padded.resize(pcm_48k.len() + OPUS_PRE_SKIP as usize, 0.0);

    let total_granule = (pcm_48k.len() as u64).saturating_add(OPUS_PRE_SKIP as u64);
    let total_frames = padded.len().div_ceil(OPUS_FRAME_SAMPLES).max(1);
    let mut frame_buf = [0.0f32; OPUS_FRAME_SAMPLES];
    let mut packet_buf = [0u8; 4000];

    for frame_idx in 0..total_frames {
        let start = frame_idx * OPUS_FRAME_SAMPLES;
        let end = (start + OPUS_FRAME_SAMPLES).min(padded.len());
        let len = end.saturating_sub(start);
        frame_buf[..len].copy_from_slice(&padded[start..end]);
        if len < OPUS_FRAME_SAMPLES {
            frame_buf[len..].fill(0.0);
        }

        let encoded_len = encoder
            .encode(&frame_buf, OPUS_FRAME_SAMPLES, &mut packet_buf)
            .map_err(|e| format!("could not encode Opus audio frame: {e:?}"))?;

        let is_last = frame_idx + 1 == total_frames;
        let granule = if is_last {
            total_granule
        } else {
            ((frame_idx + 1) * OPUS_FRAME_SAMPLES) as u64
        };
        let end_info = if is_last {
            PacketWriteEndInfo::EndStream
        } else {
            PacketWriteEndInfo::NormalPacket
        };

        writer
            .write_packet(packet_buf[..encoded_len].to_vec(), serial, end_info, granule)
            .map_err(|e| format!("could not write Ogg Opus packet: {e}"))?;
    }

    drop(writer);
    Ok(cursor.into_inner())
}

pub fn encode_voice_file(path: &Path, fallback_duration_ms: u64) -> Result<EncodedVoiceNote, String> {
    let (mono, src_rate) = decode_mono_f32(path)?;
    let decoded_duration_ms = if src_rate > 0 {
        ((mono.len() as u64) * 1000) / (src_rate as u64)
    } else {
        0
    };
    let duration_ms = if decoded_duration_ms > 0 {
        decoded_duration_ms
    } else {
        fallback_duration_ms
    };
    let waveform = extract_waveform(&mono, 48);
    let pcm_48k = resample_mono(&mono, src_rate, TARGET_SAMPLE_RATE);
    let bytes = encode_ogg_opus(&pcm_48k, src_rate)?;
    let mime_type: mime::Mime = VOICE_MIME_STR
        .parse()
        .map_err(|e| format!("invalid voice mime type: {e}"))?;
    let ts = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0);

    Ok(EncodedVoiceNote {
        bytes,
        mime_type,
        filename: format!("voice-{ts}.ogg"),
        duration_ms,
        waveform,
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn encodes_valid_ogg_opus_stream() {
        let mut pcm = Vec::with_capacity(44_100);
        for i in 0..44_100 {
            let t = i as f32 / 44_100.0;
            pcm.push((2.0 * std::f32::consts::PI * 440.0 * t).sin() * 0.4);
        }
        let resampled = resample_mono(&pcm, 44_100, TARGET_SAMPLE_RATE);
        assert_eq!(resampled.len(), 48_000);

        let ogg = encode_ogg_opus(&resampled, 44_100).expect("encode ogg opus");
        assert!(ogg.starts_with(b"OggS"));
        assert!(ogg.windows(8).any(|w| w == b"OpusHead"));
        assert!(ogg.windows(8).any(|w| w == b"OpusTags"));
        assert!(ogg.len() > 500 && ogg.len() < 12_000);

        let wf = extract_waveform(&pcm, 48).expect("waveform");
        assert_eq!(wf.len(), 48);
        assert!(wf.iter().all(|v| (0.04..=1.0).contains(v)));
    }

    #[test]
    fn decodes_wav_and_encodes_ogg_opus_end_to_end() {
        let mut wav = Vec::new();
        let sample_rate = 44_100u32;
        let num_samples = sample_rate as usize;
        let data_bytes = (num_samples * 2) as u32;
        wav.extend_from_slice(b"RIFF");
        wav.extend_from_slice(&(36 + data_bytes).to_le_bytes());
        wav.extend_from_slice(b"WAVE");
        wav.extend_from_slice(b"fmt ");
        wav.extend_from_slice(&16u32.to_le_bytes());
        wav.extend_from_slice(&1u16.to_le_bytes());
        wav.extend_from_slice(&1u16.to_le_bytes());
        wav.extend_from_slice(&sample_rate.to_le_bytes());
        wav.extend_from_slice(&(sample_rate * 2).to_le_bytes());
        wav.extend_from_slice(&2u16.to_le_bytes());
        wav.extend_from_slice(&16u16.to_le_bytes());
        wav.extend_from_slice(b"data");
        wav.extend_from_slice(&data_bytes.to_le_bytes());
        for i in 0..num_samples {
            let t = i as f32 / sample_rate as f32;
            let s = ((2.0 * std::f32::consts::PI * 440.0 * t).sin() * 12000.0) as i16;
            wav.extend_from_slice(&s.to_le_bytes());
        }

        let tmp_wav = std::env::temp_dir().join("meld_voice_test.wav");
        std::fs::write(&tmp_wav, &wav).expect("write test wav");
        let encoded = encode_voice_file(&tmp_wav, 0).expect("encode wav to ogg opus");
        let _ = std::fs::remove_file(&tmp_wav);

        assert_eq!(encoded.mime_type.as_ref(), VOICE_MIME_STR);
        assert!(encoded.filename.ends_with(".ogg"));
        assert!((950..=1050).contains(&encoded.duration_ms));
        assert!(encoded.bytes.starts_with(b"OggS"));
        assert!(encoded.waveform.as_ref().is_some_and(|w| w.len() == 48));

        let mut reader = ogg::reading::PacketReader::new(Cursor::new(encoded.bytes));
        let head = reader.read_packet_expected().expect("OpusHead");
        assert_eq!(&head.data[..8], b"OpusHead");
        let tags = reader.read_packet_expected().expect("OpusTags");
        assert_eq!(&tags.data[..8], b"OpusTags");
        let mut decoder = rusty_opus::OpusDecoder::new(TARGET_SAMPLE_RATE as i32, 1).expect("decoder");
        let mut decoded_frames = 0usize;
        let mut out = vec![0.0f32; OPUS_FRAME_SAMPLES];
        while let Some(pkt) = reader.read_packet().expect("read ogg packet") {
            let n = decoder
                .decode(&pkt.data, OPUS_FRAME_SAMPLES, &mut out)
                .expect("decode opus frame");
            decoded_frames += n;
        }
        assert!(decoded_frames >= 48_000);
    }
}
