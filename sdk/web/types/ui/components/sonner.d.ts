import * as React from "react";
import { toast as sonnerToast, type ToasterProps } from "sonner";
declare const toast: typeof sonnerToast;
declare function Toaster({ className, position, closeButton, richColors, visibleToasts, toastOptions, ...props }: ToasterProps): React.JSX.Element;
export { Toaster, toast };
export type { ToasterProps };
