Signing in with GitHub now lets you choose which repositories orso can use, and orso asks only for the permissions it needs. If you were signed in before, sign in again once to choose your repositories, then remove the old orso app from your GitHub settings.

Put a local site on GitHub from the app: Connect to GitHub links a repository you already have, or helps you make a new one on GitHub, and uploads your site in the same step when the repository is empty.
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
