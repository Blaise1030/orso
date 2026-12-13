/**
 * Sends this page's link onward from a phone, where the Mac app can't be installed: the system
 * share sheet first (Messages, Mail, AirDrop…), then the clipboard. The caller falls back to an
 * email draft when both are unavailable.
 */
export type SendLinkResult = "shared" | "copied" | "cancelled" | "failed";

type SendTarget = {
  share?: (data: { title?: string; text?: string; url?: string }) => Promise<void>;
  clipboard?: { writeText: (text: string) => Promise<void> };
};

export async function sendLink(url: string, title: string, text: string, target: SendTarget = navigator): Promise<SendLinkResult> {
  if (typeof target.share === "function") {
    try {
      await target.share({ title, text, url });
      return "shared";
    } catch (error) {
      // The visitor closed the share sheet: do nothing else. Any other error falls through to copying.
      if ((error as { name?: string } | null)?.name === "AbortError") return "cancelled";
    }
  }
  try {
    if (!target.clipboard) return "failed";
    await target.clipboard.writeText(url);
    return "copied";
  } catch {
    return "failed";
  }
}

/** An email draft to yourself with the link, for browsers that can neither share nor copy. */
export const mailtoLink = (url: string, subject: string) =>
  `mailto:?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(url)}`;
