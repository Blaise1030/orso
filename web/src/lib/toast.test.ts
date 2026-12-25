import { expect, it } from "vitest";
import { useToast } from "@nuxt/ui/composables/useToast";
import { createApp } from "vue";
import { installToast, toast } from "./toast";

// A deploy toast with a button is replaced by the next publish's, which must not keep the button.
it("replacing a toast by id drops the old one's buttons and description", async () => {
  let api!: ReturnType<typeof useToast>;
  createApp({}).runWithContext(() => (api = useToast()));
  installToast(api);
  toast.info("Not connected", { id: "deploy", description: "Why", actions: [{ label: "Set up", onClick: () => {} }] });
  await expect.poll(() => api.toasts.value.length).toBe(1);
  expect(api.toasts.value[0]).toMatchObject({ description: "Why", actions: [{ label: "Set up" }] });

  toast.success("It's live.", { id: "deploy" });

  expect(api.toasts.value).toHaveLength(1);
  expect(api.toasts.value[0]).toMatchObject({ title: "It's live.", color: "success" });
  expect(api.toasts.value[0]!.actions).toBeUndefined();
  expect(api.toasts.value[0]!.description).toBeUndefined();

  toast.loading("Waiting", { id: "deploy" });
  expect(api.toasts.value[0]!.ui).toBeDefined();
  toast.success("It's live.", { id: "deploy" });
  // The spinner's look goes with it.
  expect(api.toasts.value[0]!.ui).toBeUndefined();
});
