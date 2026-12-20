import { cn } from "@/lib/utils";

export type InsetShellOptions = {
  /** Kept for callers; the inset is flush on every side now. */
  flushTop?: boolean;
  /** Kept for callers; the inset is flush on every side now. */
  light?: boolean;
  extra?: string;
};

/** Project panels inside the shell (preview, content, design, …): flush, no frame, on the shell's own background. */
export function insetShellClass(_floating: boolean, extraOrOptions?: string | InsetShellOptions) {
  const extra = typeof extraOrOptions === "string" ? extraOrOptions : extraOrOptions?.extra;
  return cn("overflow-hidden", extra);
}
