import { reactRouter } from "@react-router/dev/vite";
import { defineConfig } from "vite";

// React Router lists the post pages (react-router.config.js) when the dev server starts. When a
// post is added or removed, drop that list so it is made again and the new post has its page.
const postPages = {
  name: "post-pages",
  configureServer(server) {
    const reload = (file) => {
      if (!file.includes("/src/content/posts/")) return;
      for (const env of Object.values(server.environments)) {
        for (const mod of env.moduleGraph.idToModuleMap.values()) {
          if (mod.id?.includes("virtual:react-router/server-build")) env.moduleGraph.invalidateModule(mod);
        }
      }
    };
    server.watcher.on("add", reload).on("unlink", reload);
  },
};

export default defineConfig({ plugins: [reactRouter(), postPages] });
