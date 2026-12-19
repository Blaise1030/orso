<!--
The next release's write-up. Write it once, here, in any PR to main; plain text, no headings.
The release PR (release-pr.yml) moves it into CHANGELOG.md under the new version's heading, above the
changelogen groups, and empties this file again. From there it is the GitHub Release note, the site's
/changelog entry, and (its first paragraph) the social post: `node .github/scripts/release-notes.mjs social`.

People who reported a fixed bug are thanked automatically: for each `fix` PR in the release, the
issues it closes ("Fixes #n") that were opened by someone outside the team get a line under "### Thanks".
To thank someone the tracker doesn't know about, write the line yourself, e.g.:

Thanks, <name>, for reporting <bug>.
-->

Your assistant can now use the preview you're looking at. Ask it to open a page, click a button or fill in a form, and you watch its pointer do it while the preview's edge glows. It also checks what it built the way a visitor would.

Chat assistants now get orso's instructions with their first message, so they know these commands. The preview no longer reloads when the assistant finishes a turn: your edits arrive live, and the page keeps its place. With assistant steps hidden, the chat no longer jumps while the assistant works. On a narrow window, the header folds its buttons into a menu instead of overlapping, and the preview shows "Loading page…" while a page loads.
