/**
 * The chat request the preview's New page button sends. The agent interviews the person (what the
 * page is for, its address, sections, navigation) before building. It stands on its own, so it also
 * works where the project's copy of the working-in-orso skill is older.
 */
export function newPagePrompt(currentPath: string): string {
  return [
    "I want to create a page.",
    "",
    "Follow the \"New pages\" steps in the working-in-orso skill: interview me first, with at most four short questions in one message (what the page is for and who it's for, its address, the sections and main call to action, and whether it goes in the navigation). Suggest an address and check it isn't taken. Then show me a short outline and wait for my OK before you build it. When it's built, tell me to open it in the preview.",
    "",
    `(I'm looking at ${currentPath} in the preview.)`,
  ].join("\n");
}
