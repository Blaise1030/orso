/**
 * The macOS desktop shell marks `<html data-desktop="macos">` before the app loads. Its window
 * has no title bar, so the app reserves room for the traffic lights and drags the window from
 * its top bars. Browsers and the PWA never see the marker.
 */
export function isMacDesktop(): boolean {
  return document.documentElement.dataset.desktop === "macos";
}

/** Whether the keyboard is a Mac's, where Mod is ⌘. A browser on a Mac counts; `isMacDesktop` is the Tauri shell. */
export function isMacPlatform(): boolean {
  return typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);
}
