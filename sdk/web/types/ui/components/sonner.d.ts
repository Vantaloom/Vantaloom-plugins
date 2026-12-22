import * as React from "react";
import { toast, type ToasterProps } from "sonner";
declare function Toaster({ className, position, closeButton, richColors, visibleToasts, toastOptions, ...props }: ToasterProps): React.JSX.Element;
export { Toaster, toast };
export type { ToasterProps };
