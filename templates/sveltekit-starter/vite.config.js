import adapter from "@sveltejs/adapter-static";
import { sveltekit } from "@sveltejs/kit/vite";
import { defineConfig } from "vite";

// A static site: `npm run build` writes it to build/.
export default defineConfig({ plugins: [sveltekit({ adapter: adapter() })] });
