import { createContext, useContext } from "react";
import type { ToastOptions, ToastVariant } from "./toastHelpers";

export interface ToastApi {
  show: (variant: ToastVariant, message: string, options?: ToastOptions) => string;
  success: (message: string, options?: ToastOptions) => string;
  info: (message: string, options?: ToastOptions) => string;
  warning: (message: string, options?: ToastOptions) => string;
  error: (message: string, options?: ToastOptions) => string;
  dismiss: (id: string) => void;
  clear: () => void;
}

const NOOP_TOAST_API: ToastApi = {
  show: (_variant, _message, options) => options?.id ?? "noop",
  success: (_message, options) => options?.id ?? "noop",
  info: (_message, options) => options?.id ?? "noop",
  warning: (_message, options) => options?.id ?? "noop",
  error: (_message, options) => options?.id ?? "noop",
  dismiss: () => undefined,
  clear: () => undefined
};

export const ToastContext = createContext<ToastApi>(NOOP_TOAST_API);

export function useToast(): ToastApi {
  return useContext(ToastContext);
}
