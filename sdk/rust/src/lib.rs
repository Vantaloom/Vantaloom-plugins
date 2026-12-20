//! Zero-dependency Rust `loopback-http` plugin SDK for Vantaloom.
//! Compiles to a <1 MB stripped native binary with ~2-3 MB idle RSS.

use std::env;
use std::io::{BufRead, BufReader, Read, Write};
use std::net::{TcpListener, TcpStream};
use std::sync::Arc;
use std::thread;

#[derive(Clone, Debug)]
pub struct PluginEnv {
    pub plugin_id: String,
    pub data_dir: String,
    pub kernel_url: String,
    pub internal_token: String,
}

impl PluginEnv {
    pub fn from_process(default_plugin_id: &str) -> Self {
        Self {
            plugin_id: env::var("VTL_PLUGIN_ID").unwrap_or_else(|_| default_plugin_id.to_string()),
            data_dir: env::var("VTL_DATA_DIR").unwrap_or_default(),
            kernel_url: env::var("VTL_KERNEL_URL").unwrap_or_default(),
            internal_token: env::var("VTL_INTERNAL_TOKEN").unwrap_or_default(),
        }
    }
}

pub struct Request {
    pub method: String,
    pub path: String,
    pub body: String,
}

pub fn serve_loopback_plugin<F>(default_plugin_id: &str, handler: F) -> std::io::Result<()>
where
    F: Fn(&Request, &PluginEnv) -> (u16, String) + Send + Sync + 'static,
{
    let env = Arc::new(PluginEnv::from_process(default_plugin_id));
    let handler = Arc::new(handler);
    let listener = TcpListener::bind("127.0.0.1:0")?;
    let addr = listener.local_addr()?;

    println!(
        "{{\"vtl_ready\":true,\"protocol\":\"vantaloom-plugin\",\"transport\":\"loopback-http\",\"addr\":\"{}\"}}",
        addr
    );
    let _ = std::io::stdout().flush();

    // Exit cleanly when kernel closes plugin stdin pipe.
    thread::spawn(|| {
        let mut buf = [0u8; 64];
        let mut stdin = std::io::stdin();
        loop {
            match stdin.read(&mut buf) {
                Ok(0) | Err(_) => std::process::exit(0),
                Ok(_) => {}
            }
        }
    });

    for stream in listener.incoming().flatten() {
        let env = Arc::clone(&env);
        let handler = Arc::clone(&handler);
        thread::spawn(move || handle_conn(stream, &env, &*handler));
    }
    Ok(())
}

fn handle_conn<F>(mut stream: TcpStream, env: &PluginEnv, handler: &F)
where
    F: Fn(&Request, &PluginEnv) -> (u16, String),
{
    let mut reader = BufReader::new(match stream.try_clone() {
        Ok(s) => s,
        Err(_) => return,
    });
    let mut req_line = String::new();
    if reader.read_line(&mut req_line).unwrap_or(0) == 0 {
        return;
    }
    let mut parts = req_line.split_whitespace();
    let method = parts.next().unwrap_or("GET").to_string();
    let path = parts.next().unwrap_or("/").to_string();

    let mut content_length: usize = 0;
    let mut token = String::new();
    loop {
        let mut line = String::new();
        if reader.read_line(&mut line).unwrap_or(0) == 0 {
            break;
        }
        let trimmed = line.trim();
        if trimmed.is_empty() {
            break;
        }
        if let Some((k, v)) = trimmed.split_once(':') {
            let k_lower = k.trim().to_ascii_lowercase();
            let v_trim = v.trim();
            if k_lower == "content-length" {
                content_length = v_trim.parse().unwrap_or(0);
            } else if k_lower == "x-vantaloom-internal-token" {
                token = v_trim.to_string();
            }
        }
    }

    if !env.internal_token.is_empty() && token != env.internal_token {
        let body = "{\"code\":\"unauthenticated\",\"message\":\"invalid internal token\"}";
        let _ = write!(
            stream,
            "HTTP/1.1 401 Unauthorized\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
            body.len(),
            body
        );
        return;
    }

    let mut body_buf = vec![0u8; content_length.min(16 * 1024 * 1024)];
    if content_length > 0 {
        let _ = reader.read_exact(&mut body_buf);
    }
    let req = Request {
        method,
        path,
        body: String::from_utf8_lossy(&body_buf).into_owned(),
    };
    let (status, resp_body) = handler(&req, env);
    let reason = if status == 200 { "OK" } else { "Error" };
    let _ = write!(
        stream,
        "HTTP/1.1 {} {}\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
        status,
        reason,
        resp_body.len(),
        resp_body
    );
}
