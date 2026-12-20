"""Vantaloom lightweight loopback-http plugin SDK for Python 3 (stdlib only)."""

from __future__ import annotations

import json
import os
import signal
import sys
import threading
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any, Callable


class PluginEnv:
    def __init__(self, default_plugin_id: str = "") -> None:
        self.plugin_id = os.environ.get("VTL_PLUGIN_ID", default_plugin_id)
        self.data_dir = os.environ.get("VTL_DATA_DIR", "")
        self.kernel_url = os.environ.get("VTL_KERNEL_URL", "").rstrip("/")
        self.internal_token = os.environ.get("VTL_INTERNAL_TOKEN", "")

    def publish_topic(self, topic: str, payload: Any) -> None:
        if not self.kernel_url:
            return
        body = json.dumps({
            "topic": topic,
            "payloadJson": payload if isinstance(payload, str) else json.dumps(payload),
        }).encode("utf-8")
        req = urllib.request.Request(
            f"{self.kernel_url}/vantaloom.kernel.v1.KernelTransportService/PublishTopic",
            data=body,
            headers={
                "Content-Type": "application/json",
                "X-Vantaloom-Internal-Token": self.internal_token,
            },
            method="POST",
        )
        with urllib.request.urlopen(req, timeout=10):
            pass


def serve_loopback_plugin(
    plugin_id: str,
    handler: Callable[[str, dict[str, Any], PluginEnv], dict[str, Any]],
) -> None:
    env = PluginEnv(plugin_id)

    class _Handler(BaseHTTPRequestHandler):
        def log_message(self, format: str, *args: Any) -> None:
            return

        def do_POST(self) -> None:
            if env.internal_token and self.headers.get("X-Vantaloom-Internal-Token") != env.internal_token:
                self._send_json(401, {"code": "unauthenticated", "message": "invalid internal token"})
                return
            length = int(self.headers.get("Content-Length", "0"))
            raw = self.rfile.read(length) if length > 0 else b"{}"
            try:
                body = json.loads(raw.decode("utf-8")) if raw else {}
            except Exception:
                body = {}
            try:
                out = handler(self.path, body, env)
                self._send_json(200, out if out is not None else {})
            except Exception as exc:
                self._send_json(500, {"code": "internal", "message": str(exc)})

        def _send_json(self, status: int, obj: dict[str, Any]) -> None:
            data = json.dumps(obj).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    server = ThreadingHTTPServer(("127.0.0.1", 0), _Handler)
    host, port = server.server_address
    sys.stdout.write(json.dumps({
        "vtl_ready": True,
        "protocol": "vantaloom-plugin",
        "transport": "loopback-http",
        "addr": f"{host}:{port}",
    }) + "\n")
    sys.stdout.flush()

    def _watch_stdin() -> None:
        try:
            sys.stdin.read()
        except Exception:
            pass
        server.shutdown()

    threading.Thread(target=_watch_stdin, daemon=True).start()
    signal.signal(signal.SIGTERM, lambda *_: threading.Thread(target=server.shutdown, daemon=True).start())
    try:
        server.serve_forever()
    finally:
        server.server_close()
