// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { PrStatus, ReviewConversation, ReviewItem } from "@/core/types";

type Route = typeof import("./fixtures").route;
let route: Route;
const call = async <T = unknown>(method: string, path: string, body?: unknown) => {
  const hit = (await route(method, path, new URLSearchParams(), body)) as { body: T; status?: number } | Response;
  return hit as { body: T; status?: number };
};
const BRANCH = "/api/changes/draft%2Flaunch-week";
const pr = async () => (await call<{ pr: PrStatus | null }>("GET", `${BRANCH}/status`)).body.pr;
const inbox = async () => (await call<{ reviews: ReviewItem[] }>("GET", "/api/projects/demo/reviews")).body.reviews;

describe("demo review and publish", () => {
  beforeEach(async () => {
    // Each test starts from a fresh demo daemon: the state lives in module singletons.
    vi.resetModules();
    vi.useFakeTimers();
    ({ route } = await import("./fixtures"));
  });

  it("lists a teammate's change that waits on you", async () => {
    expect((await inbox())[0]).toMatchObject({ number: 41, myState: "new", mine: false });
    expect((await call("GET", "/api/projects/demo/reviews/99")).status).toBe(404);
  });

  it("serves the change's diff with the head the detail reports", async () => {
    const detail = (await call<{ headSha: string }>("GET", "/api/projects/demo/reviews/41")).body;
    const diff = (await call("GET", "/api/projects/demo/reviews/41/diff")) as unknown as Response;
    expect(diff.headers.get("x-head-sha")).toBe(detail.headSha);
    expect(await diff.text()).toContain("+    \"title\": \"Simple pricing\"");
  });

  it("greenlights, and the inbox and conversation follow", async () => {
    await call("POST", "/api/projects/demo/reviews/41/decision", { decision: "greenlight", headSha: "x" });
    expect((await inbox())[0]!.myState).toBe("greenlit");
    const talk = (await call<ReviewConversation>("GET", "/api/projects/demo/reviews/41/conversation")).body;
    expect(talk.items.at(-1)).toMatchObject({ kind: "review", verdict: "greenlit" });
    expect(talk.reviewers[0]).toMatchObject({ state: "greenlit" });
  });

  it("sends back with the reviewer's comment", async () => {
    await call("POST", "/api/projects/demo/reviews/41/decision", { decision: "send_back", comment: "Keep the plan names", headSha: "x" });
    expect((await inbox())[0]!.myState).toBe("sent_back");
    const talk = (await call<ReviewConversation>("GET", "/api/projects/demo/reviews/41/conversation")).body;
    expect(talk.items.at(-1)).toMatchObject({ kind: "review", verdict: "sent_back", body: "Keep the plan names" });
  });

  it("adds a comment to the conversation and the inbox count", async () => {
    const before = (await inbox())[0]!.comments!;
    const added = (await call<{ kind: string; body: string }>("POST", "/api/projects/demo/reviews/41/comments", { body: "Looks good" })).body;
    expect(added).toMatchObject({ kind: "comment", body: "Looks good" });
    expect((await inbox())[0]!.comments).toBe(before + 1);
  });

  it("shares a draft with a deployed preview, asks for review, and goes back to draft", async () => {
    expect(await pr()).toBeNull();
    await call("POST", `${BRANCH}/share`);
    expect(await pr()).toMatchObject({ state: "draft", checks: "passing" });
    expect((await pr())!.previewUrl).toContain("preview=launch-week");
    await call("POST", `${BRANCH}/ready`);
    expect(await pr()).toMatchObject({ state: "open" });
    await call("POST", `${BRANCH}/draft`);
    expect(await pr()).toMatchObject({ state: "draft" });
  });

  it("publishes, leaves the task, and the deploy goes live", async () => {
    await call("POST", `${BRANCH}/share`);
    const published = (await call<{ pr: { state: string; mergeSha: string } }>("POST", `${BRANCH}/publish`)).body.pr;
    expect(published).toMatchObject({ state: "merged" });
    expect(published.mergeSha).toBeTruthy();
    await call("POST", `${BRANCH}/cleanup`);
    expect((await call("GET", "/api/changes/active")).status).toBe(404);
    expect((await call<{ changes: unknown[] }>("GET", "/api/changes")).body.changes).toEqual([]);
    expect((await call<{ state: string }>("GET", "/api/projects/demo/deploy")).body.state).toBe("building");
    vi.advanceTimersByTime(5000);
    expect((await call<{ state: string }>("GET", "/api/projects/demo/deploy")).body.state).toBe("live");
    expect((await call<{ url: string | null }>("GET", "/api/projects/demo/deploy-url")).body.url).toContain("http");
  });

  it("refuses a second task while one is open", async () => {
    const res = await call("POST", "/api/changes", { project: "demo", title: "Spring sale" });
    expect(res.status).toBe(409);
    expect((await call<{ branch: string }>("GET", "/api/changes/active")).body.branch).toBe("draft/launch-week");
  });

  it("names a draft started without a title New draft, as the daemon does", async () => {
    await call("POST", `${BRANCH}/publish`);
    await call("POST", `${BRANCH}/cleanup`);
    const created = (await call<{ branch: string; title: string }>("POST", "/api/changes", { project: "demo", title: "" })).body;
    expect(created.title).toBe("New draft");
  });

  it("renames the draft, and with ifNew only one still called New draft, as the daemon does", async () => {
    const rename = async (body: object) => (await call<{ title: string }>("PATCH", BRANCH, { project: "demo", ...body })).body?.title;
    expect(await rename({ title: "Design", ifNew: true })).toBe("Launch week");
    expect(await rename({ title: "Launch post" })).toBe("Launch post");
    expect((await call<{ title: string }>("GET", "/api/changes/active")).body.title).toBe("Launch post");
    await call("POST", `${BRANCH}/publish`);
    await call("POST", `${BRANCH}/cleanup`);
    await call("POST", "/api/changes", { project: "demo", title: "" });
    expect(await rename({ title: "Design", ifNew: true })).toBe("Design");
  });

  it("starts a new task after a publish, with no pull request and no edits", async () => {
    await call("POST", `${BRANCH}/publish`);
    await call("POST", `${BRANCH}/cleanup`);
    vi.advanceTimersByTime(1000); // the deploy is still building: the new task must not undo it
    const created = (await call<{ branch: string; title: string }>("POST", "/api/changes", { project: "demo", title: "Spring sale" })).body;
    expect(created).toMatchObject({ branch: "draft/spring-sale", title: "Spring sale" });
    expect((await call<{ branch: string }>("GET", "/api/changes/active")).body.branch).toBe("draft/spring-sale");
    expect(await pr()).toBeNull();
    expect((await call<{ hasEdits: boolean }>("GET", "/api/changes/x/edits")).body.hasEdits).toBe(false);
    expect((await call<{ diff: string }>("GET", "/api/branch-diff")).body.diff).toBe("");
    vi.advanceTimersByTime(5000);
    expect((await call<{ state: string }>("GET", "/api/projects/demo/deploy")).body.state).toBe("live");
  });
});
