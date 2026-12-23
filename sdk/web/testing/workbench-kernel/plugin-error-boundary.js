import { jsx } from "react/jsx-runtime";
import * as React from "react";
function PluginContent({ render }) {
  return render();
}
class SlotItemErrorBoundary extends React.Component {
  state = { failed: false, errorMessage: "" };
  static getDerivedStateFromError(err) {
    return {
      failed: true,
      errorMessage: err instanceof Error ? err.message : String(err)
    };
  }
  componentDidCatch(error) {
    const { ctx, slotId, itemId, owner } = this.props;
    const detail = error instanceof Error ? error.message : String(error);
    ctx.shell?.record("plugins", `Slot ${slotId}/${itemId} (${owner}) crashed: ${detail}`);
    ctx.emit("plugins/error", owner, error);
  }
  render() {
    if (this.state.failed) return null;
    const { children } = this.props;
    return typeof children === "function" ? /* @__PURE__ */ jsx(PluginContent, { render: children }) : children;
  }
}
class PluginViewErrorBoundary extends React.Component {
  state = { failed: false, errorMessage: "" };
  static getDerivedStateFromError(err) {
    return {
      failed: true,
      errorMessage: err instanceof Error ? err.message : String(err)
    };
  }
  componentDidUpdate(prevProps) {
    if (this.state.failed && prevProps.resetKey !== this.props.resetKey) {
      this.setState({ failed: false, errorMessage: "" });
    }
  }
  componentDidCatch(error) {
    const { ctx, pluginId, surface } = this.props;
    const detail = error instanceof Error ? error.message : String(error);
    ctx?.shell?.record("plugins", `View ${surface} (${pluginId}) crashed: ${detail}`);
    ctx?.emit("plugins/error", pluginId, error);
  }
  handleReset = () => {
    this.setState({ failed: false, errorMessage: "" });
  };
  render() {
    if (this.state.failed) {
      return this.props.renderFallback({
        errorMessage: this.state.errorMessage,
        reset: this.handleReset
      });
    }
    const { children } = this.props;
    return typeof children === "function" ? /* @__PURE__ */ jsx(PluginContent, { render: children }) : children;
  }
}
export {
  PluginViewErrorBoundary,
  SlotItemErrorBoundary
};
