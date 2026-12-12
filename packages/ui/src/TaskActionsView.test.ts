// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import TaskActionsView from "./TaskActionsView.vue";

const changes = { label: "Changes", added: 13, removed: 2 };

describe("TaskActionsView", () => {
  it("shows the counts and emits share and changes", async () => {
    const w = mount(TaskActionsView, {
      props: { share: { label: "Share preview", icon: "i-hugeicons-share-08" }, changes, statusLabel: "Draft" },
    });
    expect(w.get("[data-testid='task-changes-added']").text()).toBe("+13");
    expect(w.get("[data-testid='task-changes-removed']").text()).toBe("−2");
    expect(w.text()).toContain("Draft");
    await w.get("[data-testid='share-preview']").trigger("click");
    await w.get("[data-testid='task-changes']").trigger("click");
    expect(w.emitted("share")).toHaveLength(1);
    expect(w.emitted("changes")).toHaveLength(1);
  });

  it("omits Share when there is nothing to share and lets the consumer replace the status", () => {
    const w = mount(TaskActionsView, { props: { share: null, changes }, slots: { status: "<button>Menu</button>" } });
    expect(w.find("[data-testid='share-preview']").exists()).toBe(false);
    expect(w.text()).toContain("Menu");
  });
});
