// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";

vi.mock("@/core/daemon", () => ({
  useDaemon: () => ({ api: { health: async () => ({ version: "9.9.9" }) } }),
}));

import FeedbackButton from "./FeedbackButton.vue";

describe("FeedbackButton", () => {
  it("links to a new GitHub issue with the running version", async () => {
    const w = mount(FeedbackButton, { global: { stubs: { UTooltip: { template: "<div><slot /></div>" } } } });
    await flushPromises();
    const a = w.get("[data-testid=feedback-button]");
    const href = a.attributes("href") ?? "";
    expect(href).toContain("https://github.com/Blaise1030/orso/issues/new");
    expect(decodeURIComponent(href.replace(/\+/g, " "))).toContain("orso v9.9.9");
    expect(a.attributes("target")).toBe("_blank");
  });
});
