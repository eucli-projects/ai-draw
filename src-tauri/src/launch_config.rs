//! 启动配置：程序本体旁边可选的 launch.local.json。
//!
//! 有这个文件就按里面的实例名与数据目录启动；没有就按默认方式启动。
//! 读取只看本体所在目录，与从哪里启动无关。

use std::fs;
use std::io::ErrorKind;
use std::path::{Path, PathBuf};
use std::sync::OnceLock;

use serde::Deserialize;

pub(crate) const LAUNCH_CONFIG_FILE: &str = "launch.local.json";
pub(crate) const WEBVIEW2_USER_DATA_FOLDER_ENV: &str = "WEBVIEW2_USER_DATA_FOLDER";

/// 清理继承自父进程或系统环境的 WebView2 全局数据目录覆盖，避免压过实例隔离目录。
pub(crate) fn sanitize_webview_env() {
    std::env::remove_var(WEBVIEW2_USER_DATA_FOLDER_ENV);
}

#[derive(Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
struct LaunchConfigFile {
    instance: Option<String>,
    data_dir: Option<String>,
    /// 只在开发期给前端开发服务器用；程序本身只校验它。
    dev_server_port: Option<u16>,
}

#[derive(Debug, Default, PartialEq)]
pub(crate) struct LaunchConfig {
    instance: Option<String>,
    data_dir: Option<PathBuf>,
}

static CURRENT: OnceLock<LaunchConfig> = OnceLock::new();

/// 读取本体旁边的启动配置，整个进程只读一次。
pub(crate) fn init() -> Result<&'static LaunchConfig, String> {
    let exe_dir = crate::app_layout::current_exe_dir()?;
    let config = load_from_dir(&exe_dir)?;
    Ok(CURRENT.get_or_init(|| config))
}

/// 返回启动时读到的配置；必须先在 main 里调用 init。
pub(crate) fn current() -> &'static LaunchConfig {
    CURRENT.get().expect("启动配置尚未初始化")
}

impl LaunchConfig {
    /// 有实例名时在基础标识后追加实例名，单实例锁因此按实例区分。
    pub(crate) fn desktop_identifier(&self, base: &str) -> String {
        match &self.instance {
            Some(instance) => format!("{base}.{instance}"),
            None => base.to_string(),
        }
    }

    pub(crate) fn data_dir_override(&self) -> Option<&Path> {
        self.data_dir.as_deref()
    }

    /// 实例根目录：指定了数据目录就用它，否则以程序本体为锚。
    pub(crate) fn instance_root(&self) -> Result<PathBuf, String> {
        match self.data_dir_override() {
            Some(dir) => Ok(dir.to_path_buf()),
            None => crate::app_layout::default_instance_root(),
        }
    }

    /// 准备实例专属的浏览器内核数据目录，不设置进程级 WEBVIEW2_USER_DATA_FOLDER。
    pub(crate) fn prepare_webview_data_dir(&self) -> Result<PathBuf, String> {
        let webview_dir = self.instance_root()?.join("webview2");
        fs::create_dir_all(&webview_dir)
            .map_err(|e| format!("创建浏览器内核数据目录 {} 失败: {e}", webview_dir.display()))?;
        Ok(webview_dir)
    }
}

fn load_from_dir(dir: &Path) -> Result<LaunchConfig, String> {
    let path = dir.join(LAUNCH_CONFIG_FILE);
    let text = match fs::read_to_string(&path) {
        Ok(text) => text,
        Err(error) if error.kind() == ErrorKind::NotFound => return Ok(LaunchConfig::default()),
        Err(error) => return Err(format!("读取启动配置 {} 失败: {error}", path.display())),
    };
    parse(&text).map_err(|error| format!("启动配置 {} 不合法: {error}", path.display()))
}

fn parse(text: &str) -> Result<LaunchConfig, String> {
    let file: LaunchConfigFile = serde_json::from_str(text).map_err(|error| error.to_string())?;
    if file.dev_server_port == Some(0) {
        return Err("devServerPort 不能为 0".to_string());
    }
    let instance = match file.instance {
        None => None,
        Some(raw) => {
            let value = raw.trim();
            if !is_valid_instance(value) {
                return Err(format!(
                    "instance {raw:?} 不合法：只能以字母或数字开头，且只含字母、数字、点、下划线、连字符"
                ));
            }
            Some(value.to_string())
        }
    };
    let data_dir = match file.data_dir {
        None => None,
        Some(raw) => {
            let path = PathBuf::from(raw.trim());
            if raw.trim().is_empty() || !path.is_absolute() {
                return Err(format!("dataDir {raw:?} 必须是绝对路径"));
            }
            Some(path)
        }
    };
    Ok(LaunchConfig { instance, data_dir })
}

fn is_valid_instance(value: &str) -> bool {
    let mut chars = value.chars();
    let Some(first) = chars.next() else {
        return false;
    };
    first.is_ascii_alphanumeric() && chars.all(|ch| ch.is_ascii_alphanumeric() || matches!(ch, '.' | '_' | '-'))
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::ffi::OsString;
    use std::sync::Mutex;
    use std::time::{SystemTime, UNIX_EPOCH};

    const BASE: &str = "com.fastwindow.aidraw";
    static ENV_LOCK: Mutex<()> = Mutex::new(());

    struct WebviewEnvGuard {
        previous: Option<OsString>,
    }

    impl WebviewEnvGuard {
        fn capture() -> Self {
            Self {
                previous: std::env::var_os(WEBVIEW2_USER_DATA_FOLDER_ENV),
            }
        }
    }

    impl Drop for WebviewEnvGuard {
        fn drop(&mut self) {
            match &self.previous {
                Some(value) => std::env::set_var(WEBVIEW2_USER_DATA_FOLDER_ENV, value),
                None => std::env::remove_var(WEBVIEW2_USER_DATA_FOLDER_ENV),
            }
        }
    }

    struct TempDirGuard(PathBuf);

    impl Drop for TempDirGuard {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    fn collect_rust_files(dir: &Path, out: &mut Vec<PathBuf>) {
        let entries =
            fs::read_dir(dir).unwrap_or_else(|e| panic!("读取目录 {} 失败: {e}", dir.display()));
        for entry in entries {
            let path = entry.expect("读取目录项失败").path();
            if path.is_dir() {
                collect_rust_files(&path, out);
            } else if path.extension().and_then(|ext| ext.to_str()) == Some("rs") {
                out.push(path);
            }
        }
    }

    fn strip_line_comment(line: &str) -> &str {
        line.split("//").next().unwrap_or("")
    }

    fn references_webview2_env(code: &str) -> bool {
        code.contains("WEBVIEW2_USER_DATA_FOLDER") || code.contains("WEBVIEW2_USER_DATA_FOLDER_ENV")
    }

    fn assert_production_source_never_sets_webview2_env(path: &Path, source: &str) {
        let production = source.split("#[cfg(test)]").next().unwrap_or(source);
        let mut stripped_lines = Vec::new();
        for (index, line) in production.lines().enumerate() {
            let code = strip_line_comment(line);
            assert!(
                !(code.contains("set_var") && references_webview2_env(code)),
                "{}:{} 生产代码禁止 set_var 设置 WebView2 全局环境变量: {line}",
                path.display(),
                index + 1,
            );
            stripped_lines.push(code);
        }

        let joined = stripped_lines.join("\n");
        let mut rest = joined.as_str();
        while let Some(pos) = rest.find("set_var") {
            let after = &rest[pos..];
            let stmt = after.split(';').next().unwrap_or(after);
            assert!(
                !references_webview2_env(stmt),
                "{} 生产代码禁止跨行 set_var 设置 WebView2 全局环境变量: {stmt}",
                path.display(),
            );
            rest = &after["set_var".len()..];
        }
    }

    #[test]
    fn missing_file_means_default_launch() {
        let dir = std::env::temp_dir().join("launch-config-missing-probe");
        let config = load_from_dir(&dir).unwrap();
        assert_eq!(config, LaunchConfig::default());
        assert_eq!(config.desktop_identifier(BASE), BASE);
        assert_eq!(config.data_dir_override(), None);
    }

    #[test]
    fn instance_extends_identifier() {
        let config = parse(r#"{ "instance": "012-fix", "devServerPort": 20001 }"#).unwrap();
        assert_eq!(config.desktop_identifier(BASE), "com.fastwindow.aidraw.012-fix");
    }

    #[test]
    fn absolute_data_dir_is_used() {
        let dir = if cfg!(windows) { r"C:\dev-data\012-fix" } else { "/dev-data/012-fix" };
        let text = serde_json::json!({ "dataDir": dir }).to_string();
        let config = parse(&text).unwrap();
        assert_eq!(config.data_dir_override(), Some(Path::new(dir)));
    }

    #[test]
    fn rejects_invalid_values() {
        assert!(parse(r#"{ "instance": "" }"#).is_err());
        assert!(parse(r#"{ "instance": "../prod" }"#).is_err());
        assert!(parse(r#"{ "dataDir": "relative/path" }"#).is_err());
        assert!(parse(r#"{ "devServerPort": 0 }"#).is_err());
        assert!(parse(r#"{ "unknown": 1 }"#).is_err());
        assert!(parse("not json").is_err());
    }

    #[test]
    fn prepare_webview_data_dir_does_not_set_global_env_and_sanitize_clears_inherited_env() {
        let _lock = ENV_LOCK.lock().unwrap_or_else(|e| e.into_inner());
        let _env_guard = WebviewEnvGuard::capture();

        let unique = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .expect("系统时间异常")
            .as_nanos();
        let root = std::env::temp_dir().join(format!(
            "ai-draw-launch-config-test-{}-{unique}",
            std::process::id(),
        ));
        let _temp_guard = TempDirGuard(root.clone());
        let poison_dir = root.join("inherited-poison-webview2");
        let instance_root = root.join("instance-root");

        std::env::set_var(WEBVIEW2_USER_DATA_FOLDER_ENV, &poison_dir);
        assert_eq!(
            std::env::var_os(WEBVIEW2_USER_DATA_FOLDER_ENV),
            Some(poison_dir.as_os_str().to_os_string()),
        );

        sanitize_webview_env();
        assert_eq!(std::env::var_os(WEBVIEW2_USER_DATA_FOLDER_ENV), None);

        let config = LaunchConfig {
            instance: Some("012-isolation".to_string()),
            data_dir: Some(instance_root.clone()),
        };
        let webview_dir = config.prepare_webview_data_dir().unwrap();
        assert_eq!(webview_dir, instance_root.join("webview2"));
        assert!(webview_dir.is_dir());
        assert_eq!(std::env::var_os(WEBVIEW2_USER_DATA_FOLDER_ENV), None);
    }

    #[test]
    fn production_rust_sources_never_set_webview2_user_data_folder_env() {
        let src_dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("src");
        let mut files = Vec::new();
        collect_rust_files(&src_dir, &mut files);
        assert!(
            !files.is_empty(),
            "未在 {} 下发现 Rust 源码",
            src_dir.display(),
        );
        files.sort();
        for path in files {
            let source = fs::read_to_string(&path)
                .unwrap_or_else(|e| panic!("读取 {} 失败: {e}", path.display()));
            assert_production_source_never_sets_webview2_env(&path, &source);
        }
    }
}
