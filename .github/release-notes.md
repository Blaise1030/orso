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

The Mac app now updates itself. Orso downloads new versions in the background and tells you when one is ready: choose Restart to update.

Orso then reopens on the new version. If an agent is working or you have unsaved changes, it asks first.

To get this, install this version by hand one last time: download the DMG and drag Orso to Applications.

Orso now needs macOS 13 (Ventura) or later.
