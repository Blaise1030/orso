import { describe, expect, it, vi } from "vitest";

describe("router import order", () => {
  // App.vue reaches the changes module before main.ts imports the router. If that module imports
  // @/router back, the router reads ChangesPage before it is defined and the Changes tab renders blank.
  // Cold-imports every module after resetModules (over 6 s cold, more under load), so the 5 s default is too short.
  it("gives every project tab a component when the changes module loads first", { timeout: 30_000 }, async () => {
    vi.resetModules();
    await import("@/modules/changes");
    const { routes } = await import("@/router");
    const project = routes.find((r) => r.path === "/p/:id");
    const changes = project?.children?.find((r) => r.name === "project-changes");
    expect(changes?.component).toBeTypeOf("function");
  });
});
