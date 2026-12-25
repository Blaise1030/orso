---
title: "orso.yml: publishing and commit settings"
description: Set commit messages, how saves treat unknown keys, how Publish merges, and the labels on orso's pull requests.
category: orso-yml
order: 7
---

These keys change how orso saves and publishes your work. All of them are optional. For the rest of the file, see the [orso.yml overview](/help/orso-yml-overview/).

## `commit`

Each content save in orso is a commit on your draft. By default orso writes its own message, such as `checkpoint: Update posts/hello`. Set `commit` to write your own instead.

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `templates.create` | string | None | The message when an entry is created |
| `templates.update` | string | None | The message when an entry is saved |
| `templates.delete` | string | None | The message when an entry is deleted |
| `templates.rename` | string | None | The message when an entry is renamed |
| `allowCustomMessage` | boolean | `false` | Shows a box for your own commit message when you save content |
| `identity` | `app` or `user` | None | Read for Pages CMS files and ignored. orso always commits as you |

```yaml
commit:
  allowCustomMessage: true
  templates:
    create: "Add {name}: {filename}"
    update: "Update {path} on {branch}"
    delete: "Remove {path}"
    rename: "Move {oldPath} to {newPath}"
```

A template can use these placeholders:

| Placeholder | Becomes |
| --- | --- |
| `{action}` | `create`, `update`, `delete` or `rename` |
| `{path}` | The entry's file path in the repo |
| `{filename}` | The entry's file name |
| `{oldPath}`, `{newPath}` | The path before and after a rename |
| `{oldFilename}`, `{newFilename}` | The file name before and after a rename |
| `{name}` | The collection's `name` |
| `{owner}`, `{repo}` | The GitHub owner and repository |
| `{branch}` | The draft's branch |
| `{userName}`, `{userEmail}` | The name and email orso commits with |

A placeholder orso doesn't know becomes empty. If a template comes out empty, orso uses its own message.

When `allowCustomMessage` is `true`, the message you type wins over the template. Leave the box empty to use the template.

A collection or single file in `content` can set its own `commit` with the same keys. Each key it sets overrides the top-level one for that collection only. Keys it leaves out fall back to the top-level `commit`.

```yaml
content:
  - name: posts
    path: src/content/posts
    commit:
      templates:
        create: "New post: {filename}"
```

## `settings`

`settings` is the Pages CMS spelling. orso reads two keys from it:

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `settings.commit` | map | None | The same as `commit` |
| `settings.content.merge` | boolean | `true` | The same as `contentMerge` |

```yaml
settings:
  content:
    merge: true
  commit:
    templates:
      update: "Update {path}"
```

Use `commit` or `settings.commit`, not both. If both are set, orso uses `settings.commit`. Other keys under `settings` are kept and ignored.

## `contentMerge`

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `contentMerge` | boolean | `true` | When `true`, a save keeps keys in an entry that your fields don't describe. When `false`, a save rewrites the entry from your fields alone |

```yaml
contentMerge: false
```

Leave it on unless you want saves to clean out old keys. With `false`, a key that no field describes is removed the next time someone saves that entry.

If you set both `contentMerge` and `settings.content.merge`, they must match, or orso reports an error.

## `mergeMethod`

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `mergeMethod` | `squash` or `merge` | `squash` | How **Publish** merges a draft's pull request |

- `squash` adds the whole draft to your main branch as one commit.
- `merge` keeps each saved step as its own commit, joined by a merge commit.

If your GitHub repository doesn't allow squash merging, orso publishes with a merge commit instead and tells you.

```yaml
mergeMethod: merge
```

An empty value means the default. A value other than `squash` or `merge` is marked as a problem in **Settings** and can't be saved. If one is written in the file by hand, orso uses `squash` until you fix it.

## `prLabels`

| Key | Type | Default | What it does |
| --- | --- | --- | --- |
| `prLabels` | list of strings | `[orso]` | Labels added to the pull requests orso opens, and the labels that put a pull request in the **Drafts** list and **Reviews**. `[]` adds none |

```yaml
prLabels:
  - orso
  - content
```

Each label can be up to 50 characters. **Settings** won't save a longer label. When orso adds labels, it skips blank ones, repeats and any over 50 characters, so a bad label never stops a pull request.

The same labels decide which open pull requests the **Drafts** list offers for anyone to pick up, draft pull requests included (letter case doesn't matter). A pull request on a `content/` branch is listed even without a label, and pull requests from forks never are. **Reviews** uses the same labels and the `content/` rule, but leaves out draft pull requests and includes forks. See [Pick up a teammate's draft](/help/edit-your-first-page/#pick-up-a-teammates-draft).
