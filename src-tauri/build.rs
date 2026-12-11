use std::env;
use std::fs;
use std::path::{Path, PathBuf};
use std::process::Command;

fn has_go_files(dir: &Path) -> bool {
    let Ok(entries) = fs::read_dir(dir) else {
        return false;
    };
    for entry in entries.flatten() {
        let path = entry.path();
        if path.is_dir() {
            if has_go_files(&path) {
                return true;
            }
        } else if path.extension().and_then(|s| s.to_str()) == Some("go") {
            return true;
        }
    }
    false
}

fn build_go_engine() {
    println!("cargo:rerun-if-changed=../engine");
    println!("cargo:rerun-if-env-changed=NDK_HOME");

    let engine_dir = Path::new("../engine");
    if !has_go_files(engine_dir) {
        panic!("no .go files found in ../engine; Go engine library is not ready yet");
    }

    let out_dir = PathBuf::from(env::var("OUT_DIR").expect("OUT_DIR not set"));
    let archive_path = out_dir.join("libmeldengine.a");

    let target_os = env::var("CARGO_CFG_TARGET_OS").expect("CARGO_CFG_TARGET_OS not set");
    let target_arch = env::var("CARGO_CFG_TARGET_ARCH").expect("CARGO_CFG_TARGET_ARCH not set");

    let goos = match target_os.as_str() {
        "macos" => "darwin",
        "android" => "android",
        "linux" => "linux",
        "windows" => "windows",
        other => panic!("unsupported target_os for meld engine: {other}"),
    };

    let goarch = match target_arch.as_str() {
        "aarch64" => "arm64",
        "x86_64" => "amd64",
        "arm" => "arm",
        "x86" => "386",
        other => panic!("unsupported target_arch for meld engine: {other}"),
    };

    let mut cmd = Command::new("go");
    cmd.current_dir(engine_dir)
        .args(["build", "-buildmode=c-archive", "-o"])
        .arg(&archive_path)
        .arg(".")
        .env("CGO_ENABLED", "1")
        .env("GOOS", goos)
        .env("GOARCH", goarch);

    if target_os == "android" {
        let ndk_home = env::var("NDK_HOME").expect("NDK_HOME not set for Android target");
        let clang_name = match target_arch.as_str() {
            "aarch64" => "aarch64-linux-android24-clang",
            "x86_64" => "x86_64-linux-android24-clang",
            "arm" => "armv7a-linux-androideabi24-clang",
            "x86" => "i686-linux-android24-clang",
            other => panic!("unsupported Android target_arch: {other}"),
        };
        let host_tag = if cfg!(target_os = "macos") {
            "darwin-x86_64"
        } else if cfg!(target_os = "linux") {
            "linux-x86_64"
        } else {
            "windows-x86_64"
        };
        let cc = PathBuf::from(ndk_home)
            .join("toolchains/llvm/prebuilt")
            .join(host_tag)
            .join("bin")
            .join(clang_name);
        cmd.env("CC", cc);
    }

    let status = cmd
        .status()
        .expect("failed to execute go build for meld engine");
    if !status.success() {
        panic!("go build -buildmode=c-archive failed with status {status}");
    }

    println!("cargo:rustc-link-search=native={}", out_dir.display());
    println!("cargo:rustc-link-lib=static=meldengine");
    if target_os == "macos" {
        println!("cargo:rustc-link-lib=framework=CoreFoundation");
        println!("cargo:rustc-link-lib=framework=Security");
        println!("cargo:rustc-link-lib=resolv");
    }
    if target_os == "android" {
        println!("cargo:rustc-link-lib=log");
    }
}

fn main() {
    build_go_engine();
    tauri_build::build()
}
