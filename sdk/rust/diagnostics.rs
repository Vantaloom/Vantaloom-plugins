//! Optional reporter for single-plugin processes using ureq 2 and serde_json.
//! Include this module from the SDK checkout alongside the plugin repository.
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::mpsc::{sync_channel, SyncSender};
use std::sync::OnceLock;
use std::time::Duration;

struct Failure {
    operation: &'static str,
    code: &'static str,
    reason: &'static str,
}

static QUEUE: OnceLock<SyncSender<Failure>> = OnceLock::new();
static DROPPED: AtomicU64 = AtomicU64::new(0);

pub fn start(kernel_url: &str, plugin_id: &str, internal_token: &str) {
    if kernel_url.is_empty() || plugin_id.is_empty() || internal_token.is_empty() {
        return;
    }
    QUEUE.get_or_init(|| {
        let (send, receive) = sync_channel::<Failure>(32);
        let url = format!(
            "{}/vantaloom.kernel.v1.KernelTransportService/ReportPluginError",
            kernel_url.trim_end_matches('/')
        );
        let plugin_id = plugin_id.to_owned();
        let token = internal_token.to_owned();
        std::thread::spawn(move || {
            let agent = ureq::AgentBuilder::new().redirects(0).build();
            while let Ok(failure) = receive.recv() {
                let lost = DROPPED.swap(0, Ordering::Relaxed);
                let body = serde_json::json!({
                    "operation": failure.operation,
                    "code": failure.code,
                    "reason": failure.reason,
                    "dropped": lost.to_string(),
                });
                let result = agent
                    .post(&url)
                    .timeout(Duration::from_secs(2))
                    .set("Content-Type", "application/json")
                    .set("X-Vantaloom-Internal-Token", &token)
                    .set("X-Vantaloom-Caller-Plugin", &plugin_id)
                    .send_string(&body.to_string());
                if result.is_err() {
                    DROPPED.fetch_add(lost + 1, Ordering::Relaxed);
                }
            }
        });
        send
    });
}

/// Only pass fixed identifiers. Raw upstream errors and tool output stay in the plugin.
pub fn report(operation: &'static str, code: &'static str, reason: &'static str) {
    if let Some(queue) = QUEUE.get() {
        let failure = Failure {
            operation,
            code,
            reason,
        };
        if queue.try_send(failure).is_err() {
            DROPPED.fetch_add(1, Ordering::Relaxed);
        }
    }
}
