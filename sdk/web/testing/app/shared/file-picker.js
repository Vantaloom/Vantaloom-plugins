"use client";
import * as React from "react";
import { useManagedPlugins, useWorkbench } from "@vantaloom/workbench-kernel";
const FILE_PICKER_SERVICE = "filePicker";
function useFilePicker() {
  const ctx = useWorkbench();
  const plugins = useManagedPlugins();
  return React.useMemo(
    () => ctx.get(FILE_PICKER_SERVICE),
    // plugins 只当版本号用：插件启停后重取一次。
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [ctx, plugins]
  );
}
export {
  FILE_PICKER_SERVICE,
  useFilePicker
};
