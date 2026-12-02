import { cn } from "@/lib/utils";

export type InsetShellOptions = {
  /** Menubar hidden (Review, History): full card rounding on top. */
  flushTop?: boolean;
  /** Kept for callers; every frame is now a single hairline. */
  light?: boolean;
  extra?: string;
};

/** Border and radius for project panels inset inside the shell (preview, content, design, …). */
export function insetShellClass(floating: boolean, extraOrOptions?: string | InsetShellOptions) {
  const { flushTop, extra } =
    typeof extraOrOptions === "string" ? { extra: extraOrOptions } : (extraOrOptions ?? {});
  const radius = flushTop
    ? "rounded-xl"
    : floating
      ? "rounded-xl"
      : "rounded-t-xl rounded-b-none";
  /** Docked under the menubar: flat bottom edge into the chat column. */
  const bottomBorder = !floating && !flushTop ? "border-b-0" : undefined;
  // One hairline on every edge. (An inner highlight ring made the frame read heavy.)
  return cn("bg-sidebar overflow-hidden border border-default", radius, bottomBorder, extra);
}