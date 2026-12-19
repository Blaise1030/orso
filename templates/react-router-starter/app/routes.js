import { index, route } from "@react-router/dev/routes";

// The site's three pages. Each shares the layout in root.jsx.
export default [index("routes/home.jsx"), route("posts", "routes/posts.jsx"), route("posts/:slug", "routes/post.jsx")];
