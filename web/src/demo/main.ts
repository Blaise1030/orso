import "./install"; // first: the fake daemon must exist before the app's modules load
import ui from "@nuxt/ui/vue-plugin";
import { VueQueryPlugin } from "@tanstack/vue-query";
import { createPinia } from "pinia";
import { createApp } from "vue";
import { createMemoryHistory } from "vue-router";
import "@fontsource-variable/geist";
import "@fontsource-variable/geist-mono";
import "../index.css";
import "./enter.css";
import App from "../App.vue";
import { createAppRouter } from "../router";
import { overridePreviewHref } from "../core/previewOrigin";
import { writePref } from "@orso/utils";
import { demoStart } from "./entry";
import { dismissSetup } from "./setup";

// The real app, with its daemon traffic answered in memory (see ./daemon.ts).
// The preview frame shows the landing page that is hosting this demo. The page knows it is embedded (it is in a frame) and hides its editor toggle.
overridePreviewHref((path) => new URL(path || "/", location.origin).href);
const history = createMemoryHistory();
// Open the project directly (the demo has one), in the module that suits the site page the visitor came from.
const start = demoStart(new URLSearchParams(location.search).get("path"));
if (!start.setup) dismissSetup();
writePref("orso.preview.path.demo", start.previewPath);
history.replace(start.route);
const router = createAppRouter(history);
createApp(App).use(createPinia()).use(VueQueryPlugin).use(router).use(ui).mount("#app");
