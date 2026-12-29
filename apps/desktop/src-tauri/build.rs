fn main() {
    name_windows_program();
    tauri_build::build()
}

/// Windows calls a running program by its file description: Task Manager, the
/// list of apps that start at sign-in, "Open with". tauri-build takes that
/// from `productName`, which stays "Remote Arc" because the install folder and
/// the uninstall entry are named after it. So this build script alone is told
/// RemoteArc, on top of whatever configuration the Tauri CLI passed it; the app
/// and its installer still read the name in tauri.conf.json.
fn name_windows_program() {
    if std::env::var("CARGO_CFG_TARGET_OS").as_deref() != Ok("windows") {
        return;
    }
    let mut config = match std::env::var("TAURI_CONFIG") {
        Ok(passed) => serde_json::from_str(&passed).expect("TAURI_CONFIG is not JSON"),
        Err(_) => serde_json::json!({}),
    };
    config["productName"] = "RemoteArc".into();
    std::env::set_var("TAURI_CONFIG", config.to_string());
}
