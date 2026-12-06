import type { Device } from "@/components/ui/browser-frame";
import type { PickedElement } from "./elementPicker";

const FRAME_LABEL: Record<Device, string> = { desktop: "Desktop", tablet: "Tablet", mobile: "Mobile" };

export interface CommentPromptInput {
  note: string;
  /** The page the comment was left on. */
  path: string;
  device: Device;
  element: PickedElement;
  /** Absolute path of the element's screenshot, saved by the daemon, when there is one. */
  screenshot?: string;
}

/**
 * The first message of a comment's chat: what the designer wants, then where on the page. The
 * screenshot path has its spaces escaped, like a dropped file, so agent CLIs attach the image.
 */
export function commentPrompt({ note, path, device, element, screenshot }: CommentPromptInput): string {
  const lines = [
    note,
    "",
    "This is a comment left on the preview canvas.",
    `Page: ${path}`,
    `Frame: ${FRAME_LABEL[device]}`,
    `Element: ${element.label}`,
    `Selector: ${element.selector}`,
  ];
  if (element.file) lines.push(`Source: ${element.file}${element.loc ? `:${element.loc}` : ""}`);
  if (screenshot) lines.push(`Screenshot of the element: ${screenshot.replace(/ /g, "\\ ")}`);
  return lines.join("\n");
}
