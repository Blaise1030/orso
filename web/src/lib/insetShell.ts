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
  const fullTop = floating || flushTop;
  return cn(
    "bg-background overflow-hidden border border-default shadow-sm ring-1 ring-inset ring-black/5 dark:ring-white/10",
    fullTop ? "rounded-xl" : "rounded-t-xl",
    floating || flushTop ? undefined : "border-b-0",
    extra,
  );
}