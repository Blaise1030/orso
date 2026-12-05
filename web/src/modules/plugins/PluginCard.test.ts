// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import PluginCard from "./PluginCard.vue";
import { entry, uiGlobal } from "./fixtures";

const card = (e = entry(), state: "available" | "installed" | "folder-only" = "available") =>
  mount(PluginCard, { props: { entry: e, state }, global: uiGlobal() });

describe("PluginCard", () => {
  it("shows the Partner badge and disclosure when there is a referral_url", () => {
    const w = card();
    expect(w.text()).toContain("Partner");
    expect(w.text()).toContain("orso earns a referral fee.");
    expect(w.text()).toContain("Resend");
    expect(w.text()).toContain("Send email from your site.");
    expect(w.find("img").attributes("src")).toBe(entry().logo);
  });

  it("shows neither for a featured-only entry (partner null)", () => {
    const w = card(entry({ partner: null }));
    expect(w.text()).not.toContain("Partner");
    expect(w.text()).not.toContain("referral");
  });

  it("shows neither when referral_url is null", () => {
    const w = card(entry({ partner: { referral_url: null, disclosure: "x-disclosure" } }));
    expect(w.text()).not.toContain("Partner");
    expect(w.text()).not.toContain("x-disclosure");
  });

  it("labels the button by state and emits", async () => {
    expect(card(entry(), "available").get("button").text()).toBe("Connect");
    expect(card(entry(), "folder-only").get("button").text()).toBe("Connect to enable tools");
    const w = card(entry(), "installed");
    expect(w.get("button").text()).toBe("Disconnect");
    await w.get("button").trigger("click");
    expect(w.emitted("disconnect")).toHaveLength(1);
    const a = card();
    await a.get("button").trigger("click");
    expect(a.emitted("connect")).toHaveLength(1);
  });
});
