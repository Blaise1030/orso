/** What a person reads or hears under `root`: its text, and the attributes shown as tooltips, hints or names. */
export function readText(root: Element = document.body): string {
  const attributes = ["aria-label", "aria-description", "title", "placeholder", "alt", "data-tooltip"];
  return [root, ...root.querySelectorAll("*")]
    .flatMap((el) => [
      ...[...el.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE).map((n) => n.textContent),
      ...attributes.map((name) => el.getAttribute(name)),
    ])
    .filter(Boolean)
    .join("\n");
}
