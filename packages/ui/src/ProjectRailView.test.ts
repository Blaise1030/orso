// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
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
  it("names only the active tab and fills the start and footer slots", () => {
    const w = mount(ProjectRailView, {
      props: { modes, mode: "build", tabs, activeTab: "preview", labels },
      slots: { start: "<b>Task</b>", footer: "<i>Actions</i>" },
    });
    expect(w.get("[data-testid='rail-tab-label']").text()).toBe("Preview");
    expect(w.findAll("[data-testid^='workspace-tab-']")).toHaveLength(2);
    expect(w.get("[data-testid='project-rail-start']").text()).toBe("Task");
    expect(w.get("[data-testid='project-rail-footer']").text()).toBe("Actions");
  });

  it("hides the task and tabs while reviewing, and reports a mode switch", async () => {
    const w = mount(ProjectRailView, { props: { modes, mode: "review", reviewing: true, tabs, labels } });
    expect(w.find("[data-testid='rail-tabs']").exists()).toBe(false);
    await w.findAll("button")[1]!.trigger("click");
    expect(w.emitted("update:mode")).toEqual([["build"]]);
  });
});
