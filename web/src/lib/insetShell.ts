import { cn } from "@/lib/utils";

export type InsetShellOptions = {
  /** Menubar hidden (Review, History): full card rounding on top. */
  flushTop?: boolean;
  extra?: string;
};

/** Border and radius for project panels inset inside the shell (preview, content, design, …). */
export function insetShellClass(floating: boolean, extraOrOptions?: string | InsetShellOptions) {
  const { flushTop, extra } =
    typeof extraOrOptions === "string" ? { extra: extraOrOptions } : (extraOrOptions ?? {});
  const frame = "bg-background overflow-hidden border-x border-accented border-t-0 border-b-0";
  const depth = flushTop
    ? undefined
    : "shadow-sm ring-1 ring-inset ring-black/5 dark:ring-white/10";
  const radius = flushTop
    ? floating
      ? "rounded-t-none rounded-b-none"
      : "rounded-t-none rounded-b-xl"
    : floating
      ? "rounded-xl"
      : "rounded-t-xl rounded-b-none";
  return cn(frame, depth, radius, extra);
}