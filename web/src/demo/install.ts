// Imported first by main.ts: modules the app loads later may call the daemon as they evaluate,
// so the fake has to be in place before any of them runs.
import { installFakeDaemon } from "./daemon";

installFakeDaemon();

// Show the chat docked beside the preview (the app floats it by default), unless the visitor chose.
try {
  if (localStorage.getItem("orso.chat.panelLayout") === null) localStorage.setItem("orso.chat.panelLayout", "sidebar");
} catch {
  // Storage can be blocked in an embedded frame; the app falls back to its default.
}
