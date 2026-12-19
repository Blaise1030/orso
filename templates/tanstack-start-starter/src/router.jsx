import { createRouter } from "@tanstack/react-router";
import { routeTree } from "./routeTree.gen";

export function getRouter() {
  return createRouter({
    routeTree,
    // Addresses end in a slash: /posts/hello-orso/.
    trailingSlash: "always",
    defaultNotFoundComponent: () => <h1>Page not found</h1>,
  });
}
