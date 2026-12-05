import { describe, expect, it, vi } from "vitest";

describe("router import order", () => {
  // App.vue reaches the changes module before main.ts imports the router. If that module imports
  // @/router back, the router reads ChangesPage before it is defined and the Changes tab renders blank.
  it("gives every project tab a component when the changes module loads first", async () => {
    vi.resetModules();
    await import("@/modules/changes");
    const { routes } = await import("@/router");
    const project = routes.find((r) => r.path === "/p/:id");
    const changes = project?.children?.find((r) => r.name === "project-changes");
    expect(changes?.component).toBeTypeOf("function");
  });
});
