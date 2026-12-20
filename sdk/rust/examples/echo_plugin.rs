use vantaloom_plugin_sdk::serve_loopback_plugin;

fn main() -> std::io::Result<()> {
    serve_loopback_plugin("community.echo-rust", |req, env| {
        let body = format!(
            "{{\"pluginId\":\"{}\",\"runtime\":\"rust-std\",\"transport\":\"loopback-http\",\"path\":\"{}\"}}",
            env.plugin_id, req.path
        );
        (200, body)
    })
}
