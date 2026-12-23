import { fetchMedia, revealInFinder, saveMedia } from "./ipc";
import { showToast } from "./toast";

export const MAX_UPLOAD_BYTES = 64 * 1024 * 1024;
const MAX_CACHE_ENTRIES = 200;
const PREVIEW_MAX_DIM = 1280;

export interface MediaFetchOptions {
  mode?: "file" | "thumbnail";
  width?: number;
  height?: number;
  crop?: boolean;
}

const urlCache = new Map<string, string>();
const inFlight = new Map<string, Promise<string>>();

function cacheKey(source: string, options?: MediaFetchOptions): string {
  const mode = options?.mode ?? "file";
  const w = mode === "thumbnail" ? (options?.width ?? 640) : 0;
  const h = mode === "thumbnail" ? (options?.height ?? 640) : 0;
  const crop = mode === "thumbnail" && Boolean(options?.crop);
  return `${mode}:${w}x${h}:${crop}:${source.trim()}`;
}

function setCachedUrl(key: string, url: string): void {
  if (urlCache.has(key)) {
    urlCache.delete(key);
  }
  urlCache.set(key, url);
  while (urlCache.size > MAX_CACHE_ENTRIES) {
    const oldestKey = urlCache.keys().next().value;
    if (!oldestKey) {
      break;
    }
    const oldestUrl = urlCache.get(oldestKey);
    urlCache.delete(oldestKey);
    if (oldestUrl) {
      URL.revokeObjectURL(oldestUrl);
    }
  }
}

export function getCachedMediaUrl(
  source: string,
  options?: MediaFetchOptions,
): string | null {
  const key = cacheKey(source, options);
  const existing = urlCache.get(key);
  if (!existing) {
    return null;
  }
  urlCache.delete(key);
  urlCache.set(key, existing);
  return existing;
}

export function loadMediaUrl(
  source: string,
  mime?: string,
  options?: MediaFetchOptions,
): Promise<string> {
  const key = cacheKey(source, options);
  const cached = getCachedMediaUrl(source, options);
  if (cached) {
    return Promise.resolve(cached);
  }
  const active = inFlight.get(key);
  if (active) {
    return active;
  }

  const task = fetchMedia(source, options)
    .then((buffer) => {
      const blobType =
        options?.mode === "thumbnail"
          ? mime && mime.startsWith("image/")
            ? mime
            : "image/png"
          : mime || "application/octet-stream";
      const blob = new Blob([buffer], { type: blobType });
      const objectUrl = URL.createObjectURL(blob);
      setCachedUrl(key, objectUrl);
      return objectUrl;
    })
    .finally(() => {
      inFlight.delete(key);
    });

  inFlight.set(key, task);
  return task;
}

function previewKey(source: string): string {
  return `preview:${PREVIEW_MAX_DIM}:${source.trim()}`;
}

function decodeImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.decoding = "async";
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("image decode failed"));
    img.src = url;
  });
}

async function shrinkImageBlob(blob: Blob, maxDim: number): Promise<Blob> {
  const rawUrl = URL.createObjectURL(blob);
  try {
    const img = await decodeImage(rawUrl);
    const longest = Math.max(img.naturalWidth, img.naturalHeight);
    if (longest <= maxDim) {
      return blob;
    }
    const scale = maxDim / longest;
    const width = Math.max(1, Math.round(img.naturalWidth * scale));
    const height = Math.max(1, Math.round(img.naturalHeight * scale));
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      return blob;
    }
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(img, 0, 0, width, height);
    const type = blob.type === "image/png" ? "image/png" : "image/jpeg";
    const resized = await new Promise<Blob | null>((resolve) => {
      canvas.toBlob(resolve, type, 0.85);
    });
    return resized && resized.size > 0 ? resized : blob;
  } finally {
    URL.revokeObjectURL(rawUrl);
  }
}

export function getCachedPreviewUrl(source: string): string | null {
  const key = previewKey(source);
  const existing = urlCache.get(key);
  if (!existing) {
    return null;
  }
  urlCache.delete(key);
  urlCache.set(key, existing);
  return existing;
}

export function loadPreviewUrl(source: string, mime?: string): Promise<string> {
  const cached = getCachedPreviewUrl(source);
  if (cached) {
    return Promise.resolve(cached);
  }
  const key = previewKey(source);
  const active = inFlight.get(key);
  if (active) {
    return active;
  }

  const task = fetchMedia(source, { mode: "file" })
    .then(async (buffer) => {
      const blob = new Blob([buffer], {
        type: mime || "application/octet-stream",
      });
      const preview = await shrinkImageBlob(blob, PREVIEW_MAX_DIM);
      const objectUrl = URL.createObjectURL(preview);
      setCachedUrl(key, objectUrl);
      return objectUrl;
    })
    .catch(() => loadMediaUrl(source, mime, { mode: "thumbnail" }))
    .finally(() => {
      inFlight.delete(key);
    });

  inFlight.set(key, task);
  return task;
}

export function clearMediaCache(): void {
  for (const url of urlCache.values()) {
    URL.revokeObjectURL(url);
  }
  urlCache.clear();
  inFlight.clear();
}

export async function downloadMediaFile(
  source: string,
  filename: string,
  _mime?: string,
): Promise<string> {
  const savedPath = await saveMedia(source, filename || "download");
  const base = savedPath.split(/[/\\]/).pop() || filename || "file";
  showToast(`Saved ${base}`, {
    label: "Show in Finder",
    onClick: () => {
      void revealInFinder(savedPath).catch(() => {});
    },
  });
  return savedPath;
}

export async function copyImageToClipboard(
  source: string,
  mime?: string,
): Promise<void> {
  const buffer = await fetchMedia(source, { mode: "file" });
  const blob = new Blob([buffer], { type: mime || "image/png" });
  const rawUrl = URL.createObjectURL(blob);
  try {
    const img = await decodeImage(rawUrl);
    const canvas = document.createElement("canvas");
    canvas.width = img.naturalWidth || img.width || 1;
    canvas.height = img.naturalHeight || img.height || 1;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      throw new Error("canvas unavailable");
    }
    ctx.drawImage(img, 0, 0);
    const pngBlob = await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((b) => {
        if (b && b.size > 0) {
          resolve(b);
        } else {
          reject(new Error("png encode failed"));
        }
      }, "image/png");
    });
    await navigator.clipboard.write([
      new ClipboardItem({ "image/png": pngBlob }),
    ]);
  } finally {
    URL.revokeObjectURL(rawUrl);
  }
}

export function formatFileSize(bytes?: number): string {
  if (bytes === undefined || bytes < 0 || !Number.isFinite(bytes)) {
    return "";
  }
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(bytes >= 100 * 1024 ? 0 : 1)} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function formatDuration(ms?: number): string {
  if (ms === undefined || ms < 0 || !Number.isFinite(ms)) {
    return "";
  }
  const totalSec = Math.max(0, Math.round(ms / 1000));
  const hours = Math.floor(totalSec / 3600);
  const minutes = Math.floor((totalSec % 3600) / 60);
  const seconds = totalSec % 60;
  const padSec = seconds.toString().padStart(2, "0");
  if (hours > 0) {
    return `${hours}:${minutes.toString().padStart(2, "0")}:${padSec}`;
  }
  return `${minutes}:${padSec}`;
}

export function shortMimeLabel(mime?: string, filename?: string): string {
  if (filename) {
    const idx = filename.lastIndexOf(".");
    if (idx > 0 && idx < filename.length - 1) {
      const ext = filename.slice(idx + 1).trim();
      if (ext.length <= 6 && /^[a-zA-Z0-9]+$/.test(ext)) {
        return ext.toUpperCase();
      }
    }
  }
  if (!mime) {
    return "FILE";
  }
  const sub = mime.split("/")[1]?.split(";")[0]?.trim() ?? "";
  if (!sub || sub === "octet-stream") {
    return "FILE";
  }
  return sub.slice(0, 8).toUpperCase();
}

export function inferMimeFromFile(file: File): string {
  if (file.type && file.type.includes("/")) {
    return file.type;
  }
  const ext = file.name.split(".").pop()?.toLowerCase() ?? "";
  switch (ext) {
    case "jpg":
    case "jpeg":
      return "image/jpeg";
    case "png":
      return "image/png";
    case "webp":
      return "image/webp";
    case "gif":
      return "image/gif";
    case "heic":
      return "image/heic";
    case "mp4":
    case "m4v":
      return "video/mp4";
    case "mov":
      return "video/quicktime";
    case "webm":
      return "video/webm";
    case "mp3":
      return "audio/mpeg";
    case "ogg":
    case "opus":
      return "audio/ogg";
    case "m4a":
      return "audio/mp4";
    case "wav":
      return "audio/wav";
    case "pdf":
      return "application/pdf";
    case "zip":
      return "application/zip";
    case "txt":
      return "text/plain";
    default:
      return "application/octet-stream";
  }
}

export function readVideoMetadata(
  file: File,
): Promise<{ width?: number; height?: number; durationMs?: number }> {
  return new Promise((resolve) => {
    const url = URL.createObjectURL(file);
    const video = document.createElement("video");
    video.preload = "metadata";
    video.muted = true;
    video.onloadedmetadata = () => {
      const width = video.videoWidth > 0 ? video.videoWidth : undefined;
      const height = video.videoHeight > 0 ? video.videoHeight : undefined;
      const durationMs =
        Number.isFinite(video.duration) && video.duration > 0
          ? Math.round(video.duration * 1000)
          : undefined;
      URL.revokeObjectURL(url);
      resolve({ width, height, durationMs });
    };
    video.onerror = () => {
      URL.revokeObjectURL(url);
      resolve({});
    };
    video.src = url;
  });
}

export function readAudioDuration(file: File): Promise<number | undefined> {
  return new Promise((resolve) => {
    const url = URL.createObjectURL(file);
    const audio = document.createElement("audio");
    audio.preload = "metadata";
    audio.onloadedmetadata = () => {
      const durationMs =
        Number.isFinite(audio.duration) && audio.duration > 0
          ? Math.round(audio.duration * 1000)
          : undefined;
      URL.revokeObjectURL(url);
      resolve(durationMs);
    };
    audio.onerror = () => {
      URL.revokeObjectURL(url);
      resolve(undefined);
    };
    audio.src = url;
  });
}

export function mediaTooLargeBytes(err: unknown): number | null {
  const message = err instanceof Error ? err.message : String(err ?? "");
  const match = /media_too_large:\s*(\d+)/.exec(message);
  if (!match) {
    return null;
  }
  const bytes = Number(match[1]);
  return Number.isFinite(bytes) && bytes > 0 ? bytes : null;
}
