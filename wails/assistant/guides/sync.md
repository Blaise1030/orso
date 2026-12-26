# Getting the latest version of the live site

`<live>` is the default branch: `main`, unless `git rev-parse --abbrev-ref origin/HEAD` prints another (`origin/master` means `<live>` is `master`). With no `origin`, it is `main`.

1. Save your work first: `git add -A && git commit -m "<summary>"`.
2. `git fetch origin <live> && git merge origin/<live>`, or just `git merge <live>` without a remote.
3. If it conflicts, resolve it keeping the intent of both sides. Run nothing destructive, and ask the person in plain words when the right result is unclear.
4. Tell them in plain words, such as "I brought in the latest version of the site".

Never rebase, and don't push: the app shares drafts.
