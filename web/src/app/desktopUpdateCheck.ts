/** The link to the newest release's DMG, for when the Mac app can't install an update itself. */

const RELEASES = "https://github.com/Blaise1030/orso/releases/latest";

export type MacDmgArch = "aarch64-apple-darwin" | "x86_64-apple-darwin";

export function dmgUrl(arch: MacDmgArch): string {
  return `${RELEASES}/download/orso-${arch}.dmg`;
}

export function releasesPageUrl(): string {
  return RELEASES;
}

/**
 * The Mac's architecture for the DMG asset name, from the marker the desktop shell sets
 * (`wails/daemon.go`). The shell asks the hardware, so an Apple Silicon
 * Mac running the Intel build under Rosetta still gets the Apple Silicon download. The user agent can't be used:
 * WKWebView says "Intel Mac OS X" on every Mac. No marker → null, and the prompt links the
 * releases page instead of guessing.
 */
export function detectMacArch(root: HTMLElement = document.documentElement): MacDmgArch | null {
  switch (root.dataset.desktopArch) {
    case "aarch64":
      return "aarch64-apple-darwin";
    case "x86_64":
      return "x86_64-apple-darwin";
    default:
      return null;
  }
}

export function downloadUrlForArch(arch: MacDmgArch | null): string {
  return arch ? dmgUrl(arch) : releasesPageUrl();
}
