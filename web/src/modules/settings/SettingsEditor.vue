<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { basicSetup } from "codemirror";
import { Compartment, EditorState, Prec } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { defaultHighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { json } from "@codemirror/lang-json";
import { yaml } from "@codemirror/lang-yaml";
import { forceLinting, linter, lintGutter, type Diagnostic } from "@codemirror/lint";
import { oneDark } from "@codemirror/theme-one-dark";
import { useTheme } from "@/lib/theme";
import { isYamlFile, settingsDiagnostics, type SettingsProblem } from "./settingsLint";

/**
 * The settings file as editable text, YAML for `orso.yml` or JSON for `orso.json`: syntax and
 * the zod schema are linted inline, with the daemon's own errors (`problems`) marked at their keys.
 */
const props = withDefaults(defineProps<{ modelValue: string; file: string; problems?: SettingsProblem[]; readonly?: boolean }>(), {
  problems: () => [],
  readonly: false,
});
const emit = defineEmits<{ "update:modelValue": [value: string]; diagnostics: [value: Diagnostic[]] }>();

const theme = useTheme();
const host = ref<HTMLElement | null>(null);
let view: EditorView | null = null;
const themeSlot = new Compartment();
const editableSlot = new Compartment();
const languageSlot = new Compartment();
const language = () => (isYamlFile(props.file) ? yaml() : json());

const colorTheme = () => (theme.resolved.value === "dark" ? oneDark : syntaxHighlighting(defaultHighlightStyle));
const editable = () => [EditorState.readOnly.of(props.readonly), EditorView.editable.of(!props.readonly)];

function lint(v: EditorView) {
  const found = settingsDiagnostics(v.state.doc.toString(), props.file, props.problems);
  emit("diagnostics", found);
  return found;
}

onMounted(() => {
  if (!host.value) return;
  view = new EditorView({
    parent: host.value,
    state: EditorState.create({
      doc: props.modelValue,
      extensions: [
        basicSetup,
        languageSlot.of(language()),
        linter(lint, { delay: 250 }),
        lintGutter(),
        EditorView.lineWrapping,
        themeSlot.of(colorTheme()),
        editableSlot.of(editable()),
        EditorView.updateListener.of((u) => {
          if (u.docChanged) emit("update:modelValue", u.state.doc.toString());
        }),
        EditorView.contentAttributes.of({ "aria-label": props.file, "data-testid": "settings-input" }),
        // Highest precedence, so the app's chrome wins over basicSetup and the color theme.
        Prec.highest(EditorView.theme({
          "&": { fontSize: "12px", backgroundColor: "transparent !important" },
          "&.cm-focused": { outline: "none" },
          // The panel scrolls vertically; the editor grows with its text and only scrolls long lines sideways.
          ".cm-scroller": { overflowX: "auto", overflowY: "visible", fontFamily: "var(--font-mono, ui-monospace, monospace)" },
          ".cm-gutters": { backgroundColor: "transparent", border: "none" },
          // basicSetup brings line numbers; only the lint and fold gutters stay.
          ".cm-gutter.cm-lineNumbers": { display: "none !important" },
          ".cm-activeLineGutter": { backgroundColor: "transparent" },
          ".cm-content": { padding: "8px 0" },
        })),
      ],
    }),
  });
});

// Discard, reload and saves replace the text from outside; typing never round-trips here.
watch(() => props.modelValue, (text) => {
  if (!view || view.state.doc.toString() === text) return;
  view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } });
});
watch(() => props.problems, () => { if (view) forceLinting(view); }, { deep: true });
watch(() => props.file, () => view?.dispatch({ effects: languageSlot.reconfigure(language()) }));
watch(() => props.readonly, () => view?.dispatch({ effects: editableSlot.reconfigure(editable()) }));
watch(theme.resolved, () => view?.dispatch({ effects: themeSlot.reconfigure(colorTheme()) }));
onBeforeUnmount(() => { view?.destroy(); view = null; });

defineExpose({ focus: () => view?.focus() });
</script>

<template>
  <div ref="host" class="settings-editor w-full" data-testid="settings-editor" />
</template>

<style scoped>
.settings-editor :deep(.cm-editor) {
  height: 100%;
}
</style>
