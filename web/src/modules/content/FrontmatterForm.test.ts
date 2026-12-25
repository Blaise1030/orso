// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EditorView } from "@codemirror/view";
import { nextTick, reactive } from "vue";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import { useChangesStore } from "@/modules/changes";
import { useContentStore } from "./store";
import DatePicker from "./DatePicker.vue";
import USelect from "@nuxt/ui/components/Select.vue";
import UInputTags from "@nuxt/ui/components/InputTags.vue";
import FrontmatterForm from "./FrontmatterForm.vue";
import { REFERENCE_ENTRIES } from "./references";
import type { FieldDescriptor } from "@/core/types";
/** A Nuxt UI component wrapper; its generic props type does not survive `findComponent`. */
type AnyWrapper = Omit<VueWrapper, "props"> & { props(key: string): unknown };

const h = vi.hoisted(() => ({ daemon: null as FakeDaemon | null }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon ?? createFakeDaemon() }));
vi.mock("@/infrastructure", () => ({ useDaemon: () => h.daemon ?? createFakeDaemon() }));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn(), warning: vi.fn(), info: vi.fn(), dismiss: vi.fn() }));
vi.mock("@/lib/toast", () => ({ toast: toastMock }));

beforeEach(() => {
  h.daemon = null;
  vi.clearAllMocks();
  setActivePinia(createPinia());
});

const str: FieldDescriptor = { type: "string", required: true };
const descriptor: FieldDescriptor = {
  type: "object", required: true,
  properties: {
    title: str,
    nick: { type: "string", required: false },
    pubDate: { type: "date", required: true },
    kind: { type: "enum", required: true, values: ["news", "guide"] },
    featured: { type: "boolean", required: true },
    order: { type: "number", required: true },
    tags: { type: "array", required: false, items: str },
    seo: { type: "object", required: true, properties: { noindex: { type: "boolean", required: true } } },
    section: { type: "union", required: true, discriminator: "type", variants: [
      { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["hero"] }, heading: str } },
      { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["cta"] }, label: str } },
    ] },
    related: { type: "array", required: false, items: { type: "reference", required: true, collection: "blog" } },
    coverImage: { type: "image", required: false },
    custom: { type: "unsupported", required: true, reason: "Unknown custom refinement cannot be represented" },
  },
};
function render(value: Record<string, unknown>) {
  const w = mount(FrontmatterForm, { props: { descriptor, modelValue: value, errors: {}, "onUpdate:modelValue": (v: unknown) => w.setProps({ modelValue: v }) } });
  return w;
}
const value = () => ({ title: "Hi", pubDate: "2026-01-02", kind: "news", featured: true, order: 3, tags: ["a"], seo: { noindex: false }, section: { type: "hero", heading: "H" }, related: ["welcome"], coverImage: "src/assets/blog/x.png", custom: { a: 1 } });

it("calls the document's own title the display title", async () => {
  const w = render({});
  // UFormField points its label at the input's id once the input has mounted.
  await nextTick();
  expect(w.get('label[for="field-title"]').text()).toContain("Display title");
  // A title nested inside another object keeps its plain name.
  const nested = mount(FrontmatterForm, {
    props: { descriptor: { type: "object", required: true, properties: { title: str } }, label: "seo", path: ["seo"], modelValue: { title: "x" } },
  });
  await nextTick();
  expect(nested.get('label[for="field-seo.title"]').text()).toContain("Title");
  expect(nested.get('label[for="field-seo.title"]').text()).not.toContain("Display");
});

it("shows a placeholder named after the field in empty text inputs", () => {
  const w = render({});
  expect(w.get('[data-testid="field-nick"]').attributes("placeholder")).toBe("Enter nick");
  expect(w.get('[data-testid="field-order"]').attributes("placeholder")).toBe("Enter order");
  const camel = mount(FrontmatterForm, { props: { descriptor: str, label: "coverAlt", modelValue: "" } });
  expect(camel.get("input").attributes("placeholder")).toBe("Enter cover alt");
});

/** The Select whose trigger carries `id`; selects are driven through their model since their menus are portalled. */
function select(w: VueWrapper, id: string) {
  const found = w.findAllComponents(USelect).find(s => s.find(`[data-testid="${id}"]`).exists()) as unknown as AnyWrapper | undefined;
  if (!found) throw new Error(`no select ${id}`);
  return { items: () => (found.props("items") as { value: string }[]).map(i => i.value), text: () => found.get(`[data-testid="${id}"]`).text(), value: () => found.props("modelValue"), choose: async (v: string) => { found.vm.$emit("update:modelValue", v); await nextTick(); } };
}

/** The tag field: the input carries the test id, the tags sit beside it in the root. */
const tagsOf = (w: VueWrapper) => w.findAllComponents(UInputTags).find(t => t.find('[data-testid="field-tags"]').exists())!;

it("maps each descriptor type to a control holding the loaded value", async () => {
  const w = render(value());
  await flushPromises(); // the date picker loads lazily
  const val = (id: string) => (w.get(`[data-testid="${id}"]`).element as HTMLInputElement).value;
  expect(val("field-title")).toBe("Hi");
  expect(w.get('[data-testid="field-pubDate"]').text()).toBe("Jan 2, 2026");
  expect(select(w, "field-kind").value()).toBe("news");
  expect(w.get('[data-testid="field-featured"]').attributes("aria-checked")).toBe("true");
  expect(val("field-order")).toBe("3");
  expect(tagsOf(w).findAll('[data-slot="itemText"]').map(t => t.text())).toEqual(["a"]);
  expect(w.get('[data-testid="field-seo.noindex"]').attributes("aria-checked")).toBe("false");
  expect(select(w, "field-section").value()).toBe("hero");
  expect(val("field-section.heading")).toBe("H");
  expect(w.find('[data-testid="field-section.label"]').exists()).toBe(false);
  expect(val("field-related.0")).toBe("welcome");
  expect(w.get('[data-testid="field-coverImage-uploader"] img').attributes("src")).toBe("src/assets/blog/x.png");
  expect(w.get('[data-testid="field-custom-readonly"]').text()).toContain("Unknown custom refinement");
});

it("emits typed values for edits, array changes, variant switches, and cleared optionals", async () => {
  const w = render(value());
  await w.get('[data-testid="field-order"]').setValue("7");
  await w.get('[data-testid="field-featured"]').trigger("click");
  await select(w, "field-kind").choose("guide");
  const tags = w.get('input[data-testid="field-tags"]');
  await tags.setValue("b, c");
  await tags.trigger("keydown", { key: "Enter" });
  await tagsOf(w).findAll('[data-slot="item"]').find(t => t.text() === "a")!.get('[data-slot="itemDelete"]').trigger("click");
  await select(w, "field-section").choose("cta");
  await w.get('[data-testid="field-section.label"]').setValue("Go");
  await w.get('[data-testid="field-coverImage-uploader"] [data-slot="fileTrailingButton"]').trigger("click");
  w.findComponent(DatePicker).vm.$emit("update:modelValue", "2026-03-04");
  await nextTick();
  const out = w.props("modelValue") as Record<string, unknown>;
  expect(out).toMatchObject({ order: 7, featured: false, kind: "guide", tags: ["b", "c"], pubDate: "2026-03-04", section: { type: "cta", label: "Go" } });
  expect("coverImage" in out).toBe(false);
});

it("adds tags on Enter or blur, skips duplicates, and removes the last one on Backspace", async () => {
  // The tags field (Nuxt UI `UInputTags`) keeps the behaviour of the old tag input.
  const w = render(value());
  const tags = () => (w.props("modelValue") as { tags: string[] }).tags;
  const input = w.get('input[data-testid="field-tags"]');
  await input.setValue("a");
  await input.trigger("keydown", { key: "Enter" }); await flushPromises();
  expect(tags()).toEqual(["a"]);
  await input.setValue("b");
  await input.trigger("blur"); await flushPromises();
  expect(tags()).toEqual(["a", "b"]);
  await input.trigger("keydown", { key: "Backspace" }); await flushPromises();
  await input.trigger("keydown", { key: "Backspace" }); await flushPromises();
  expect(tags()).toEqual(["a"]);
});

it("an optional date picker offers Clear", async () => {
  const w = mount(DatePicker, { props: { modelValue: "2026-01-02", clearable: true }, attachTo: document.body });
  await w.get("button").trigger("click");
  await flushPromises();
  const clear = document.querySelector<HTMLButtonElement>('[data-testid="date-picker-clear"]');
  expect(document.querySelector('[data-testid="date-picker-calendar"]')).not.toBeNull();
  clear!.click();
  expect(w.emitted("update:modelValue")).toEqual([[undefined]]);
  w.unmount();
});

it("shows validation messages under the field path", () => {
  const w = mount(FrontmatterForm, { props: { descriptor, modelValue: value(), errors: { "section.heading": "Required", title: "Too short" } } });
  expect(w.get('[data-testid="field-title-error"]').text()).toBe("title: Too short");
  expect(w.get('[data-testid="field-section.heading-error"]').text()).toContain("section.heading: Required");
});

it("offers existing target entries for reference fields and keeps a missing value visible", async () => {
  const loaded = reactive<Record<string, string[]>>({});
  const load = vi.fn((collection: string) => { loaded[collection] = ["welcome", "launch-week"]; });
  const w = mount(FrontmatterForm, {
    props: { descriptor, modelValue: { ...value(), related: ["welcome", "", "gone"] }, errors: {}, "onUpdate:modelValue": (v: unknown) => w.setProps({ modelValue: v }) },
    global: { provide: { [REFERENCE_ENTRIES as symbol]: { entries: (c: string) => loaded[c], load } } },
  });
  await w.vm.$nextTick();
  expect(load).toHaveBeenCalledWith("blog");
  expect(select(w, "field-related.0").value()).toBe("welcome");
  expect(select(w, "field-related.1").value()).toBeUndefined();
  expect(select(w, "field-related.1").text()).toBe("Choose a blog entry");
  expect(select(w, "field-related.2").value()).toBe("gone");
  expect(select(w, "field-related.0").items()).toEqual(["welcome", "launch-week"]);
  expect(select(w, "field-related.2").items()).toEqual(["welcome", "launch-week", "gone"]);
  await select(w, "field-related.1").choose("launch-week");
  expect((w.props("modelValue") as { related: string[] }).related).toEqual(["welcome", "launch-week", "gone"]);
});

describe("lists and options", () => {
  const faqList: FieldDescriptor = { type: "object", required: true, properties: {
    faq: { type: "array", required: true, minItems: 1, maxItems: 2, collapsed: true, summary: "{index}. {fields.question}",
      items: { type: "object", required: true, properties: { question: str } } },
    tags: { type: "array", required: false, items: { type: "enum", required: true, values: ["news", "guide"] } },
  } };
  function renderList(value: Record<string, unknown>) {
    const w = mount(FrontmatterForm, { props: { descriptor: faqList, modelValue: value, errors: {}, "onUpdate:modelValue": (v: unknown) => w.setProps({ modelValue: v }) } });
    return w;
  }
  const last = (w: VueWrapper) => (w as unknown as AnyWrapper).props("modelValue") as Record<string, unknown>;

  it("collapsed items show the summary and open on click", async () => {
    const w = renderList({ faq: [{ question: "Question" }] });
    expect(w.get('[data-testid="field-faq-summary-0"]').text()).toBe("1. Question");
    expect(w.get('[data-testid="field-faq-body-0"]').attributes("style")).toContain("display: none");
    await w.get('[data-testid="field-faq-summary-0"]').trigger("click");
    expect(w.get('[data-testid="field-faq-body-0"]').attributes("style") ?? "").not.toContain("display: none");
  });

  it("keeps the list within min and max, and a new item opens", async () => {
    const w = renderList({ faq: [{ question: "Q" }] });
    expect(w.get('[data-testid="field-faq-remove-0"]').attributes("disabled")).toBeDefined();
    await w.get('[data-testid="field-faq-add"]').trigger("click");
    expect((last(w).faq as unknown[]).length).toBe(2);
    expect(w.get('[data-testid="field-faq-body-1"]').attributes("style") ?? "").not.toContain("display: none");
    expect(w.get('[data-testid="field-faq-add"]').attributes("disabled")).toBeDefined();
    expect(w.get('[data-testid="field-faq-remove-0"]').attributes("disabled")).toBeUndefined();
  });

  it("moves an item with Alt+Up on its handle", async () => {
    const w = renderList({ faq: [{ question: "A" }, { question: "B" }] });
    await w.get('[data-testid="field-faq-handle-1"]').trigger("keydown", { key: "ArrowUp", altKey: true });
    expect(last(w).faq).toEqual([{ question: "B" }, { question: "A" }]);
    expect(w.get('[data-testid="field-faq-summary-0"]').text()).toBe("1. B");
  });

  it("keeps focus on the moved item's handle, so Alt+Up can repeat", async () => {
    const w = mount(FrontmatterForm, { attachTo: document.body, props: { descriptor: faqList, modelValue: { faq: [{ question: "A" }, { question: "B" }] }, errors: {}, "onUpdate:modelValue": (v: unknown) => w.setProps({ modelValue: v }) } });
    (w.get('[data-testid="field-faq-handle-1"]').element as HTMLElement).focus();
    await w.get('[data-testid="field-faq-handle-1"]').trigger("keydown", { key: "ArrowUp", altKey: true });
    await nextTick();
    expect(document.activeElement?.getAttribute("data-testid")).toBe("field-faq-handle-0");
    // At the top already: a further Alt+Up changes nothing.
    await w.get('[data-testid="field-faq-handle-0"]').trigger("keydown", { key: "ArrowUp", altKey: true });
    expect(last(w).faq).toEqual([{ question: "B" }, { question: "A" }]);
    w.unmount();
  });

  it("keeps focus in its own form when forms side by side share test ids", async () => {
    const mountOne = () => {
      const w = mount(FrontmatterForm, { attachTo: document.body, props: { descriptor: faqList, modelValue: { faq: [{ question: "A" }, { question: "B" }] }, errors: {}, "onUpdate:modelValue": (v: unknown) => w.setProps({ modelValue: v }) } });
      return w;
    };
    const first = mountOne();
    const second = mountOne();
    await second.get('[data-testid="field-faq-handle-1"]').trigger("keydown", { key: "ArrowUp", altKey: true });
    await nextTick();
    expect(document.activeElement).toBe(second.get('[data-testid="field-faq-handle-0"]').element);
    expect(last(first).faq).toEqual([{ question: "A" }, { question: "B" }]);
    first.unmount(); second.unmount();
  });

  it("a multiple select stores a list, and none left unsets an optional one", async () => {
    const w = renderList({ faq: [{ question: "Q" }] });
    const select = w.findAllComponents(USelect).find(c => c.find('[data-testid="field-tags"]').exists()) as unknown as AnyWrapper;
    expect(select.props("multiple")).toBe(true);
    select.vm.$emit("update:modelValue", ["news", "guide"]);
    await nextTick();
    expect(last(w).tags).toEqual(["news", "guide"]);
    select.vm.$emit("update:modelValue", []);
    await nextTick();
    expect("tags" in last(w)).toBe(false);
  });
});

describe("readonly", () => {
  /** Every field type, each marked read-only. */
  const locked = (d: FieldDescriptor): FieldDescriptor => ({ ...d, readonly: true });
  const everyType: FieldDescriptor = {
    type: "object", required: true,
    properties: Object.fromEntries(Object.entries<FieldDescriptor>({ ...descriptor.properties!, code: { type: "code", required: false }, summary: { type: "string", required: false, multiline: true }, color: { type: "color", required: false }, refText: { type: "reference", required: false, collection: "blog" } }).map(([n, d]) => [n, locked(d)])),
  };
  const isDisabled = (w: VueWrapper, selector: string) => w.get(selector).attributes("disabled") !== undefined;

  it("disables every input type", async () => {
    const loaded = reactive<Record<string, string[]>>({ blog: ["welcome"] });
    const w = mount(FrontmatterForm, {
      props: { descriptor: everyType, modelValue: { ...value(), code: "a {}", color: "#ff0000", refText: "welcome" } },
      global: { provide: { [REFERENCE_ENTRIES as symbol]: { entries: (c: string) => (c === "blog" ? undefined : loaded[c]), load: () => {} } } },
    });
    await flushPromises();
    for (const id of ["field-title", "field-nick", "field-pubDate", "field-kind", "field-featured", "field-order", "field-tags", "field-seo.noindex", "field-section", "field-section.heading", "field-related.0", "field-summary", "field-color", "field-color-picker", "field-refText"]) {
      expect(isDisabled(w, `[data-testid="${id}"]`), id).toBe(true);
    }
    expect(isDisabled(w, '[data-testid="field-coverImage-uploader"] input[type="file"]')).toBe(true);
    // A code field is a CodeMirror editor, not an input: it is read-only rather than disabled.
    await vi.waitFor(async () => { await flushPromises(); expect(w.find('[data-testid="field-code"] .cm-editor').exists()).toBe(true); }, { timeout: 15_000 });
    expect(EditorView.findFromDOM(w.get('[data-testid="field-code"] .cm-editor').element as HTMLElement)!.state.readOnly).toBe(true);
    // Lists offer no way to add or remove items.
    expect(w.find('[data-testid="field-related-add"]').exists()).toBe(false);
    expect(w.find('[data-testid="field-related-remove-0"]').exists()).toBe(false);
  });

  it("lets the image be cleared and the tags be deleted by no button", async () => {
    const onUpdate = vi.fn();
    const w = mount(FrontmatterForm, { props: { descriptor: everyType, modelValue: value(), "onUpdate:modelValue": onUpdate } });
    await flushPromises();
    const clear = w.find('[data-testid="field-coverImage-uploader"] [data-slot="fileTrailingButton"]');
    if (clear.exists()) await clear.trigger("click");
    for (const del of tagsOf(w).findAll('[data-slot="itemDelete"]')) await del.trigger("click");
    await tagsOf(w).get('input[data-testid="field-tags"]').trigger("keydown", { key: "Backspace" });
    await flushPromises();
    expect(onUpdate).not.toHaveBeenCalled();
  });

  it("keeps the remove button only after the last list item holding a read-only value", async () => {
    const links: FieldDescriptor = { type: "array", required: true, items: { type: "object", required: true, properties: { url: locked(str), label: str } } };
    const w = mount(FrontmatterForm, { props: { descriptor: links, path: ["links"], modelValue: [{ url: "", label: "a" }, { url: "u", label: "b" }, { url: "", label: "c" }] } });
    await flushPromises();
    // Removing item 0 would move item 1's value into its place.
    expect(w.find('[data-testid="field-links-remove-0"]').exists()).toBe(false);
    expect(w.find('[data-testid="field-links-remove-1"]').exists()).toBe(false);
    expect(w.find('[data-testid="field-links-remove-2"]').exists()).toBe(true);
    expect(w.find('[data-testid="field-links-add"]').exists()).toBe(true);
  });

  it("does not let a block holding a read-only value switch to another type", async () => {
    const blocks: FieldDescriptor = { type: "union", required: true, discriminator: "type", variants: [
      { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["hero"] }, id: locked(str), heading: str } },
      { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["cta"] }, label: str } },
    ] };
    const held = mount(FrontmatterForm, { props: { descriptor: blocks, path: ["section"], modelValue: { type: "hero", id: "x", heading: "H" } } });
    expect(isDisabled(held, '[data-testid="field-section"]')).toBe(true);
    expect(isDisabled(held, '[data-testid="field-section.heading"]')).toBe(false);
    const empty = mount(FrontmatterForm, { props: { descriptor: blocks, path: ["section"], modelValue: { type: "hero", id: "", heading: "H" } } });
    expect(isDisabled(empty, '[data-testid="field-section"]')).toBe(false);
  });

  it("disables the reference select", async () => {
    const w = mount(FrontmatterForm, {
      props: { descriptor: locked({ type: "reference", required: true, collection: "blog" }), modelValue: "welcome", path: ["author"] },
      global: { provide: { [REFERENCE_ENTRIES as symbol]: { entries: () => ["welcome"], load: () => {} } } },
    });
    await flushPromises();
    expect(isDisabled(w, '[data-testid="field-author"]')).toBe(true);
  });

  it("is inherited by nested fields of a read-only object, list or union", async () => {
    const w = mount(FrontmatterForm, {
      props: {
        descriptor: {
          type: "object", required: true, properties: {
            seo: locked({ type: "object", required: true, properties: { canonical: str, noindex: { type: "boolean", required: true } } }),
            links: locked({ type: "array", required: true, items: { type: "object", required: true, properties: { url: str } } }),
            section: locked(descriptor.properties!.section!),
            title: str,
          },
        },
        modelValue: { seo: { canonical: "x", noindex: false }, links: [{ url: "u" }], section: { type: "hero", heading: "H" }, title: "T" },
      },
    });
    await flushPromises();
    for (const id of ["field-seo.canonical", "field-seo.noindex", "field-links.0.url", "field-section", "field-section.heading"]) {
      expect(isDisabled(w, `[data-testid="${id}"]`), id).toBe(true);
    }
    expect(w.find('[data-testid="field-links-add"]').exists()).toBe(false);
    expect(isDisabled(w, '[data-testid="field-title"]')).toBe(false);
  });
});

describe("text and code fields", () => {
  /** The CodeMirror view inside a code field, once its lazy editor has mounted. */
  async function codeView(w: VueWrapper, id: string) {
    await vi.waitFor(async () => { await flushPromises(); expect(w.find(`[data-testid="${id}"] .cm-content`).exists()).toBe(true); });
    return EditorView.findFromDOM(w.get(`[data-testid="${id}"] .cm-editor`).element as HTMLElement)!;
  }
  const one = (name: string, d: FieldDescriptor, modelValue: unknown) => {
    const descriptor: FieldDescriptor = { type: "object", required: true, properties: { [name]: d } };
    const w = mount(FrontmatterForm, { props: { descriptor, modelValue, "onUpdate:modelValue": (v: unknown) => w.setProps({ modelValue: v }) } });
    return w;
  };

  it("edits a multiline string in a textarea and keeps its newlines", async () => {
    const w = one("summary", { type: "string", required: true, multiline: true }, { summary: "First" });
    const box = w.get('[data-testid="field-summary"]');
    expect(box.element.tagName).toBe("TEXTAREA");
    await box.setValue("First\nSecond");
    expect(w.props("modelValue")).toEqual({ summary: "First\nSecond" });
  });

  it("keeps a plain string on one line", () => {
    const w = one("title", str, { title: "Hi" });
    expect(w.get('[data-testid="field-title"]').element.tagName).toBe("INPUT");
  });

  it("highlights a code field in its language and writes edits back", async () => {
    const w = one("css", { type: "code", required: true, language: "css" }, { css: "a { color: red; }" });
    const view = await codeView(w, "field-css");
    await vi.waitFor(() => expect(w.find('[data-testid="field-css"] .tok-propertyName').text()).toBe("color"));
    view.dispatch({ changes: { from: view.state.doc.length, insert: "\nb { margin: 0; }" } });
    await flushPromises();
    expect(w.props("modelValue")).toEqual({ css: "a { color: red; }\nb { margin: 0; }" });
  });

  it("shows a code field without a known language as plain text", async () => {
    const w = one("snippet", { type: "code", required: true, language: "cobol" }, { snippet: "a { color: red; }" });
    await codeView(w, "field-snippet");
    expect(w.find('[data-testid="field-snippet"] .tok-propertyName').exists()).toBe(false);
  });

  it("does not let a readonly code field be edited", async () => {
    const w = one("css", { type: "code", required: true, language: "css", readonly: true }, { css: "a {}" });
    const view = await codeView(w, "field-css");
    expect(view.state.readOnly).toBe(true);
  });
});

it("names each union variant by its label, and stores its name", async () => {
  const hero: FieldDescriptor = { type: "union", required: true, discriminator: "type", variants: [
    { type: "object", required: true, label: "Video clip", properties: { type: { type: "literal", required: true, values: ["video"] }, url: str } },
    { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["image"] }, src: str } },
  ] };
  const w = mount(FrontmatterForm, { props: { descriptor: hero, path: ["hero"], modelValue: { type: "image", src: "a.png" }, "onUpdate:modelValue": (v: unknown) => w.setProps({ modelValue: v }) } });
  const found = w.findAllComponents(USelect).find(s => s.find('[data-testid="field-hero"]').exists()) as unknown as AnyWrapper;
  // A variant without a label is shown by its name.
  expect(found.props("items")).toEqual([{ label: "Video clip", value: "video" }, { label: "image", value: "image" }]);
  await select(w, "field-hero").choose("video");
  // Switching variant drops the old variant's fields.
  expect(w.props("modelValue")).toEqual({ type: "video", url: "" });
});

it("locks the fields of a read-only union variant", () => {
  const hero: FieldDescriptor = { type: "union", required: true, discriminator: "type", variants: [
    { type: "object", required: true, readonly: true, properties: { type: { type: "literal", required: true, values: ["video"] }, url: str } },
  ] };
  const w = mount(FrontmatterForm, { props: { descriptor: hero, path: ["hero"], modelValue: { type: "video", url: "u" } } });
  expect(w.get('[data-testid="field-hero.url"]').attributes("disabled")).toBeDefined();
});

it("leaves a stored union value that names no variant as it is", async () => {
  const hero: FieldDescriptor = { type: "union", required: true, discriminator: "type", variants: [
    { type: "object", required: true, properties: { type: { type: "literal", required: true, values: ["video"] }, url: str } },
  ] };
  const onUpdate = vi.fn();
  const w = mount(FrontmatterForm, { props: { descriptor: hero, path: ["hero"], modelValue: { type: "gallery", items: 3 }, "onUpdate:modelValue": onUpdate } });
  await nextTick();
  // No variant is chosen, so no variant's fields show and nothing is rewritten.
  expect(select(w, "field-hero").value()).toBe("gallery");
  expect(w.find('[data-testid="field-hero.url"]').exists()).toBe(false);
  expect(onUpdate).not.toHaveBeenCalled();
});

it("edits one language of a localized field and leaves the others in the map", async () => {
  const { ref } = await import("vue");
  const { DEFAULT_LOCALE, EDITING_LOCALE } = await import("./editingLocale");
  const locale = ref("fr");
  const onUpdate = vi.fn();
  const desc: FieldDescriptor = {
    type: "object", required: true,
    properties: {
      title: { type: "string", required: true, localized: true },
      price: { type: "number", required: true },
    },
  };
  const w = mount(FrontmatterForm, {
    props: {
      descriptor: desc,
      modelValue: { title: { en: "Red mug" }, price: 12 },
      "onUpdate:modelValue": (v: unknown) => { onUpdate(v); void w.setProps({ modelValue: v }); },
    },
    global: { provide: { [EDITING_LOCALE as symbol]: locale, [DEFAULT_LOCALE as symbol]: ref("en") } },
  });
  await nextTick();
  expect((w.get('[data-testid="field-title"]').element as HTMLInputElement).value).toBe("");
  expect((w.get('[data-testid="field-price"]').element as HTMLInputElement).value).toBe("12");
  await w.get('[data-testid="field-title"]').setValue("Mug rouge");
  expect(onUpdate).toHaveBeenLastCalledWith({ title: { en: "Red mug", fr: "Mug rouge" }, price: 12 });
  // A shared field stays a scalar even while editing French.
  await w.get('[data-testid="field-price"]').setValue("15");
  expect(onUpdate).toHaveBeenLastCalledWith({ title: { en: "Red mug", fr: "Mug rouge" }, price: 15 });
  locale.value = "en";
  await nextTick();
  // Remount is not required: the provided locale drives which slot is shown.
  expect((w.get('[data-testid="field-title"]').element as HTMLInputElement).value).toBe("Red mug");
  expect((w.get('[data-testid="field-price"]').element as HTMLInputElement).value).toBe("15");
});

it("shows a legacy scalar in every language and promotes it on first edit", async () => {
  const { ref } = await import("vue");
  const { DEFAULT_LOCALE, EDITING_LOCALE } = await import("./editingLocale");
  const locale = ref("fr");
  const onUpdate = vi.fn();
  const w = mount(FrontmatterForm, {
    props: {
      descriptor: {
        type: "object", required: true,
        properties: { title: { type: "string", required: true, localized: true } },
      },
      modelValue: { title: "Red mug" },
      "onUpdate:modelValue": (v: unknown) => { onUpdate(v); void w.setProps({ modelValue: v }); },
    },
    global: { provide: { [EDITING_LOCALE as symbol]: locale, [DEFAULT_LOCALE as symbol]: ref("en") } },
  });
  await nextTick();
  expect((w.get('[data-testid="field-title"]').element as HTMLInputElement).value).toBe("Red mug");
  await w.get('[data-testid="field-title"]').setValue("Mug rouge");
  expect(onUpdate).toHaveBeenLastCalledWith({ title: { en: "Red mug", fr: "Mug rouge" } });
});

it("shows title.fr errors under the title control", async () => {
  const { ref } = await import("vue");
  const { DEFAULT_LOCALE, EDITING_LOCALE } = await import("./editingLocale");
  const w = mount(FrontmatterForm, {
    props: {
      descriptor: {
        type: "object", required: true,
        properties: { title: { type: "string", required: true, localized: true } },
      },
      modelValue: { title: { en: "Red mug", fr: "" } },
      errors: { "title.fr": "required" },
    },
    global: { provide: { [EDITING_LOCALE as symbol]: ref("fr"), [DEFAULT_LOCALE as symbol]: ref("en") } },
  });
  await nextTick();
  expect(w.text()).toContain("required");
});

it("shows a failed upload from a file field under that field, and toasts nothing", async () => {
  const listing = { library: "files", input: "public/files", output: "/files", path: "", folders: [], files: [], page: 1, perPage: 60, total: 0 };
  h.daemon = createFakeDaemon({
    listMedia: async () => listing,
    uploadMedia: async () => { throw new ApiError("BADREQ", "brochure.pdf is not allowed", 400); },
  });
  setActivePinia(createPinia());
  useContentStore().media = [{ name: "files", input: "public/files", output: "/files" }];
  useChangesStore().active = { branch: "content/a", title: "X" };
  const w = mount(FrontmatterForm, { props: {
    descriptor: { type: "object", required: true, properties: { brochure: { type: "file", required: false } } },
    modelValue: {}, errors: {},
  } });
  const input = w.get('[data-testid="field-brochure-file"]');
  Object.defineProperty(input.element, "files", { value: [new File(["x"], "brochure.pdf", { type: "application/pdf" })], configurable: true });
  await input.trigger("change"); await flushPromises();
  expect(w.get('[data-testid="field-brochure-error"]').text()).toBe("brochure.pdf is not allowed");
  expect(toastMock.error).not.toHaveBeenCalled();
  w.unmount();
});

it("a file field uploads on the Live site too: the file lands on a new draft and the field takes its URL", async () => {
  const listing = { library: "files", input: "public/files", output: "/files", path: "", folders: [], files: [], page: 1, perPage: 60, total: 0 };
  const stored = { name: "brochure.pdf", path: "brochure.pdf", url: "/files/brochure.pdf", size: 1 };
  const uploadMedia = vi.fn().mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "Start a change first", 409)).mockResolvedValue({ files: [stored] });
  h.daemon = createFakeDaemon({ listMedia: async () => listing, uploadMedia, createChange: async (_p: string, title: string) => ({ branch: "content/media", title }) });
  setActivePinia(createPinia());
  Object.assign(useContentStore(), { media: [{ name: "files", input: "public/files", output: "/files" }], projectId: "p" });
  useChangesStore().projectId = "p";
  const w = mount(FrontmatterForm, { props: {
    descriptor: { type: "object", required: true, properties: { brochure: { type: "file", required: false } } },
    modelValue: {}, errors: {},
  } });
  const input = w.get('[data-testid="field-brochure-file"]');
  Object.defineProperty(input.element, "files", { value: [new File(["x"], "brochure.pdf", { type: "application/pdf" })], configurable: true });
  await input.trigger("change"); await flushPromises();
  expect(uploadMedia.mock.calls.map(c => c[2].branch)).toEqual(["main", "content/media"]);
  expect(w.emitted("update:modelValue")?.at(-1)).toEqual([{ brochure: "/files/brochure.pdf" }]);
  w.unmount();
});
