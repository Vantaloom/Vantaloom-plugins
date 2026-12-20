import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
from vantaloom_plugin import serve_loopback_plugin

serve_loopback_plugin(
    "community.echo-py",
    lambda path, body, env: {
        "pluginId": env.plugin_id,
        "runtime": f"python-{sys.version_info.major}.{sys.version_info.minor}",
        "transport": "loopback-http",
        "path": path,
        "echo": body,
    },
)
