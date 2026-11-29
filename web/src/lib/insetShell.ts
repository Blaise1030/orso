import { cn } from "@/lib/utils";

export type InsetShellOptions = {
  /** Menubar hidden (Review, History): full card rounding on top. */
  flushTop?: boolean;
  /** Single hairline border without the inset ring (History, Review). */
  light?: boolean;
  extra?: string;
};

/** Border and radius for project panels inset inside the shell (preview, content, design, …). */
export function insetShellClass(floating: boolean, extraOrOptions?: string | InsetShellOptions) {
  const { flushTop, light, extra } =
    typeof extraOrOptions === "string" ? { extra: extraOrOptions } : (extraOrOptions ?? {});
  const radius = flushTop
    ? "rounded-xl"
    : floating
      ? "rounded-xl"
      : "rounded-t-xl rounded-b-none";
  /** Docked under the menubar: flat bottom edge into the chat column. */
  const bottomBorder = !floating && !flushTop ? "border-b-0" : undefined;
  const frame = light
    ? "border border-default"
    : "border border-default ring-1 ring-inset ring-black/5 dark:ring-white/10";
  return cn("bg-background overflow-hidden", frame, radius, bottomBorder, extra);
}