// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { route } from "./fixtures";

const call = (method: string, path: string, body?: unknown) => route(method, path, new URLSearchParams(), body);
const pr = async () => ((await call("GET", "/api/changes/task%2Flaunch-week/status")) as { body: { pr: { state: string; checks: string; previewUrl: string | null } | null } }).body.pr;

describe("demo review and publish", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("lists a teammate's change, and a greenlight moves it on", async () => {
    const inbox = (await call("GET", "/api/projects/demo/reviews")) as { body: { reviews: { number: number; myState: string }[] } };
    expect(inbox.body.reviews[0]).toMatchObject({ number: 41, myState: "new" });
    await call("POST", "/api/projects/demo/reviews/41/decision", { decision: "greenlight", headSha: "x" });
    const after = (await call("GET", "/api/projects/demo/reviews")) as typeof inbox;
    expect(after.body.reviews[0]!.myState).toBe("greenlit");
  });

  it("shares, asks for review, publishes, then leaves the task", async () => {
    expect(await pr()).toBeNull();
    await call("POST", "/api/changes/task%2Flaunch-week/share");
    expect(await pr()).toMatchObject({ state: "draft", checks: "pending", previewUrl: null });
    vi.advanceTimersByTime(4000);
    expect(await pr()).toMatchObject({ checks: "passing" });
    expect((await pr())!.previewUrl).toContain("preview=launch-week");
    await call("POST", "/api/changes/task%2Flaunch-week/ready");
    expect(await pr()).toMatchObject({ state: "open" });
    const published = (await call("POST", "/api/changes/task%2Flaunch-week/publish")) as { body: { pr: { state: string; mergeSha: string } } };
    expect(published.body.pr.state).toBe("merged");
    await call("POST", "/api/changes/task%2Flaunch-week/cleanup");
    expect(((await call("GET", "/api/changes/active")) as { status: number }).status).toBe(404);
    expect(((await call("GET", "/api/projects/demo/deploy")) as { body: { state: string } }).body.state).toBe("building");
    vi.advanceTimersByTime(5000);
    expect(((await call("GET", "/api/projects/demo/deploy")) as { body: { state: string } }).body.state).toBe("live");
  });

  it("starts a new task after a publish, with no pull request and no edits", async () => {
    const created = (await call("POST", "/api/changes", { project: "demo", title: "Spring sale" })) as { body: { branch: string; title: string } };
    expect(created.body).toMatchObject({ branch: "task/spring-sale", title: "Spring sale" });
    expect(((await call("GET", "/api/changes/active")) as { body: { branch: string } }).body.branch).toBe("task/spring-sale");
    expect(await pr()).toBeNull();
    expect(((await call("GET", "/api/changes/x/edits")) as { body: { hasEdits: boolean } }).body.hasEdits).toBe(false);
    expect(((await call("GET", "/api/branch-diff")) as { body: { diff: string } }).body.diff).toBe("");
  });
});
