---
title: "orso.yml: components"
description: Define a group of fields once in components and reuse it in any collection with component.
category: orso-yml
order: 4
---

`components` holds field definitions you want to reuse. Define a group of fields once, such as SEO fields, and use it in any collection, file, object or block. It works the same way as in Pages CMS.

## Define a component in `components`

`components` is a map. Each key is the component's name, and each value is a field definition, written the same way as a field in `fields` (see [Fields](/help/orso-yml-fields/)). Most components are an `object` with nested `fields`. A component doesn't need a `name` of its own: the field that uses it gives the name.

| Key | Type | Default | What it does |
| --- | ---- | ------- | ------------ |
| `components` | map of field definitions | none | Reusable fields, by name. |
| `components.<name>` | field definition | none | One component. It must be an object with a `type`, or a `component` of its own. |

```yaml
components:
  seo:
    type: object
    label: SEO
    fields:
      - { name: title, type: string }
      - { name: description, type: text }
```

## Use a component

A field uses a component with `component` instead of `type`. The field's `name` is where the value is stored in the entry.

| Key on the field | Type | Default | What it does |
| ---------------- | ---- | ------- | ------------ |
| `component` | string | none | The name of a component in `components`. Use it instead of `type`. |
| `label` | string | the component's `label` | Overrides the component's label for this field. |
| `required` | boolean | `true` | Overrides whether a value is needed. `true` written out also refuses an empty value. |
| `readonly` | boolean | `false` | Shows the field, and every field inside it, read-only. |
| `list` | `true` or object | none | Lets writers add several, each one a copy of the component. |
| `hidden` | boolean | `false` | Leaves the field out of the form and keeps its value. |
| `localized` | boolean | `false` | Stores one value per language, in a collection with `i18n.scheme: fields`. See [Localization](/help/orso-yml-localization/#every-language-in-one-file). |

```yaml
components:
  seo:
    type: object
    label: SEO
    fields:
      - { name: title, type: string }
      - { name: description, type: text }
content:
  - name: posts
    path: src/content/posts
    pattern: "*.md"
    fields:
      - { name: title, type: string, required: true }
      - { name: seo, component: seo }
  - name: pages
    path: src/content/pages
    pattern: "*.md"
    fields:
      - { name: title, type: string, required: true }
      - { name: seo, component: seo, label: Search engines, required: false }
```

orso puts the component in place of each `component` field when it loads the collection. The entry form shows the SEO title and description as if you had written them in both collections. Because `label` and `required` on the field win, one component can be required in one collection and optional in another.

A component can use other components in its own `fields`, and inside its blocks.

![A Search engines group in the entry form, with a search title and a search description](../../../assets/helpDocs/orso-yml-components/component-in-form.webp)

## Rules

orso checks these when it loads `orso.yml` and when you save settings. If one fails, the Content tab shows the error, naming the collection the problem is in.

- A field sets exactly one of `type` or `component`. Both is an error, and so is neither.
- The component must exist in `components`. An unknown name is an error, not a silent skip.
- A component must not use itself, directly or in a circle. `a` using `b` using `a` is refused as a component cycle.
- Each value in `components` must be an object field definition.

You can also manage components in the app: open **Settings** for the project and go to **Components** in the **Form** view. If the file has no components yet, choose the **Components** button to add the section. **Save** writes `components` back to `orso.yml`.

For where components are used, see [Content](/help/orso-yml-content/).
