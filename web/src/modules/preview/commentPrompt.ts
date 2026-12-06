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

/** One line of page-supplied text: control characters and line breaks collapsed, and cut short. */
function pageText(value: string, max = 200): string {
  // eslint-disable-next-line no-control-regex
  const line = value.replace(/[\u0000-\u001f\u007f\u2028\u2029\s]+/g, " ").trim();
  return line.length > max ? `${line.slice(0, max - 1)}…` : line;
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
    // The page chose these; each stays on its own line, so it can't add lines of its own.
    `Page: ${pageText(path)}`,
    `Frame: ${FRAME_LABEL[device]}`,
    `Element: ${pageText(element.label)}`,
    `Selector: ${pageText(element.selector, 400)}`,
  ];
  if (element.file) {
    lines.push(`Source: ${pageText(element.file)}${element.loc ? `:${pageText(element.loc, 20)}` : ""}`);
  }
  if (screenshot) lines.push(`Screenshot of the element: ${screenshot.replace(/ /g, "\\ ")}`);
  return lines.join("\n");
}
