// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import ProjectRailView from "./ProjectRailView.vue";

const labels = { rail: "Project", mode: "Mode", tabs: "Edit tabs" };
const modes = [
  { value: "review", label: "Reviews" },
  { value: "build", label: "My work" },
];
const tabs = [
  { id: "preview", label: "Preview", icon: "i-hugeicons-computer-video" },
  { id: "content", label: "Content", icon: "i-hugeicons-file-01" },
];

describe("ProjectRailView", () => {
  it("names the active tab, lists them all in its menu, and fills the footer slot", async () => {
    const w = mount(ProjectRailView, {
      props: { modes, mode: "build", tabs, activeTab: "preview", labels },
      slots: { footer: "<i>Actions</i>" },
      attachTo: document.body,
    });
    expect(w.get("[data-testid='rail-tabs']").text()).toBe("Preview");
    await w.get("[data-testid='rail-tabs']").trigger("click");
    await flushPromises();
    expect([...document.body.querySelectorAll("[data-testid^='workspace-tab-']")].map((t) => t.textContent!.trim())).toEqual(["Preview", "Content"]);
    expect(w.get("[data-testid='project-rail-footer']").text()).toBe("Actions");
    w.unmount();
  });

  it("hides the task and tabs while reviewing, and reports a mode switch", async () => {
    const w = mount(ProjectRailView, { props: { modes, mode: "review", reviewing: true, tabs, labels } });
    expect(w.find("[data-testid='rail-tabs']").exists()).toBe(false);
    await w.findAll("button")[1]!.trigger("click");
    expect(w.emitted("update:mode")).toEqual([["build"]]);
  });
});
