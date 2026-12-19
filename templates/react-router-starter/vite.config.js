import path from "node:path";
import { reactRouter } from "@react-router/dev/vite";
import { defineConfig } from "vite";

// React Router lists the post pages (react-router.config.js) when the dev server starts. When a
// post is added or removed, drop that list so it is made again and the new post has its page.
// It relies on React Router's virtual server-build module; the e2e test checks it after upgrades.
const postPages = {
  name: "post-pages",
  configureServer(server) {
    const posts = path.resolve(server.config.root, "src/content/posts");
    const reload = (file) => {
      if (path.dirname(path.resolve(file)) !== posts) return;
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
