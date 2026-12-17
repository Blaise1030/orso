<script setup lang="ts">
// The composer's text box: plain text with badges inline (TipTap). Its model is the composer
// string, badges as tokens (`promptTokens.ts`). Enter and paste go to the parent first, which
// may take them (send, attach files) by calling `preventDefault`.
import { onBeforeUnmount, watch } from "vue";
import { Editor, EditorContent, VueNodeViewRenderer } from "@tiptap/vue-3";
import { Node, type JSONContent } from "@tiptap/core";
import type { Node as PMNode } from "@tiptap/pm/model";
import StarterKit from "@tiptap/starter-kit";
import { Placeholder } from "@tiptap/extensions";
import PromptReference from "./PromptReference.vue";
import { promptParts, referenceToken } from "./promptTokens";

const props = defineProps<{ placeholder: string }>();
const text = defineModel<string>({ default: "" });
const emit = defineEmits<{ keydown: [event: KeyboardEvent]; paste: [event: ClipboardEvent] }>();

const Reference = Node.create({
  name: "reference",
  group: "inline",
  inline: true,
  atom: true,
  selectable: true,
  addAttributes: () => ({ full: { default: "" } }),
  parseHTML: () => [{ tag: "span[data-reference]", getAttrs: (el) => ({ full: (el as HTMLElement).dataset.reference ?? "" }) }],
  renderHTML: ({ node }) => ["span", { "data-reference": node.attrs.full }, String(node.attrs.full)],
  // Copied as text, a badge is its reference text.
  renderText: ({ node }) => String(node.attrs.full),
  addNodeView: () => VueNodeViewRenderer(PromptReference),
});

/** The model string as a document: one paragraph per line, badges as reference nodes. */
function toDoc(value: string): JSONContent {
  return {
    type: "doc",
    content: value.split("\n").map((line) => {
      const content = promptParts(line).map((part) =>
        part.kind === "text" ? { type: "text", text: part.text } : { type: "reference", attrs: { full: part.full } },
      );
      return content.length ? { type: "paragraph", content } : { type: "paragraph" };
    }),
  };
}

/** The document back as the model string. */
function toText(doc: PMNode): string {
  const lines: string[] = [];
  doc.forEach((block) => {
    let line = "";
    block.forEach((node) => {
      if (node.type.name === "reference") line += referenceToken(String(node.attrs.full));
      else if (node.type.name === "hardBreak") line += "\n";
      else line += node.text ?? "";
    });
    lines.push(line);
  });
  return lines.join("\n");
}

// Made in setup, not on mount (`useEditor`), so the input is there from the first render.
const editor = new Editor({
  content: toDoc(text.value),
  extensions: [
    StarterKit.configure({
      blockquote: false, bold: false, bulletList: false, code: false, codeBlock: false, heading: false,
      horizontalRule: false, italic: false, link: false, listItem: false, listKeymap: false, orderedList: false,
      strike: false, underline: false, trailingNode: false, dropcursor: false, gapcursor: false,
    }),
    Placeholder.configure({ placeholder: () => props.placeholder }),
    Reference,
  ],
  editorProps: {
    attributes: {
      "data-testid": "chat-input",
      role: "textbox",
      "aria-multiline": "true",
      "aria-label": props.placeholder,
      class: "max-h-48 min-h-10 w-full overflow-y-auto py-1 text-sm text-highlighted outline-none",
    },
    handleKeyDown: (_view, event) => {
      emit("keydown", event);
      return event.defaultPrevented;
    },
    handlePaste: (_view, event) => {
      emit("paste", event);
      return event.defaultPrevented;
    },
  },
  onUpdate: ({ editor: e }) => {
    const value = toText(e.state.doc);
    if (value !== text.value) text.value = value;
  },
});

// Outside changes (cleared after send, a draft restored, a badge's screenshot arrived).
watch(text, (value) => {
  if (editor.isDestroyed || value === toText(editor.state.doc)) return;
  editor.commands.setContent(toDoc(value), { emitUpdate: false });
});

onBeforeUnmount(() => editor.destroy());

defineExpose({
  focus: () => editor.commands.focus("end"),
  /** Put a badge for `full` where the cursor is, followed by a space to keep typing. */
  insertReference(full: string) {
    editor.chain().focus().insertContent([{ type: "reference", attrs: { full } }, { type: "text", text: " " }]).run();
  },
});
</script>

<template>
  <EditorContent :editor="editor" class="prompt-editor w-full" />
</template>

<style scoped>
.prompt-editor :deep(p.is-editor-empty:first-child::before) {
  content: attr(data-placeholder);
  float: left;
  height: 0;
  pointer-events: none;
  color: var(--ui-text-dimmed);
}
.prompt-editor :deep(p) {
  margin: 0;
}
</style>
