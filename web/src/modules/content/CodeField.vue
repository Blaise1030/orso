<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Compartment, EditorState } from "@codemirror/state";
import { EditorView, keymap, lineNumbers, placeholder as placeholderText } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { defaultHighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { classHighlighter } from "@lezer/highlight";
import { oneDark } from "@codemirror/theme-one-dark";
import { useTheme } from "@/lib/theme";
import { languageForName } from "@/lib/codeLanguage";

/** A `code` field: an editable CodeMirror editor highlighted in the field's language. */
const props = defineProps<{ modelValue: string; language?: string; readonly?: boolean; placeholder?: string }>();
const emit = defineEmits<{ "update:modelValue": [value: string] }>();

const theme = useTheme();
const host = ref<HTMLElement | null>(null);
let view: EditorView | null = null;
const themeSlot = new Compartment();
const languageSlot = new Compartment();
const readonlySlot = new Compartment();

const colorTheme = () => (theme.resolved.value === "dark" ? oneDark : syntaxHighlighting(defaultHighlightStyle));
const language = () => languageForName(props.language) ?? [];
const locked = () => [EditorState.readOnly.of(!!props.readonly), EditorView.editable.of(!props.readonly)];

onMounted(() => {
  view = new EditorView({
    parent: host.value!,
    state: EditorState.create({
      doc: props.modelValue,
      extensions: [
        lineNumbers(),
        history(),
        keymap.of([...defaultKeymap, ...historyKeymap, indentWithTab]),
        EditorView.lineWrapping,
        themeSlot.of(colorTheme()),
        // Stable `tok-*` classes beside the theme's colours, so tests and styles can name tokens.
        syntaxHighlighting(classHighlighter),
        languageSlot.of(language()),
        readonlySlot.of(locked()),
        ...(props.placeholder ? [placeholderText(props.placeholder)] : []),
        EditorView.updateListener.of((u) => { if (u.docChanged) emit("update:modelValue", u.state.doc.toString()); }),
        EditorView.theme({
          "&": { fontSize: "12px", backgroundColor: "transparent !important" },
          "&.cm-focused": { outline: "none" },
          ".cm-scroller": { fontFamily: "var(--font-mono, ui-monospace, monospace)", minHeight: "8rem", maxHeight: "24rem", overflow: "auto" },
          ".cm-gutters": { backgroundColor: "transparent", border: "none" },
        }),
      ],
    }),
  });
});

// Outside changes (a reload, a reverted draft) replace the text; the editor's own edits already match.
watch(() => props.modelValue, (value) => {
  if (view && value !== view.state.doc.toString()) view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value } });
});
watch(() => props.language, () => view?.dispatch({ effects: languageSlot.reconfigure(language()) }));
watch(() => props.readonly, () => view?.dispatch({ effects: readonlySlot.reconfigure(locked()) }));
watch(theme.resolved, () => view?.dispatch({ effects: themeSlot.reconfigure(colorTheme()) }));
onBeforeUnmount(() => { view?.destroy(); view = null; });
</script>

<template>
  <div ref="host" class="w-full overflow-hidden rounded-md border border-default focus-within:border-primary"/>
</template>
