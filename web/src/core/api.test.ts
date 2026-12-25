import { describe, expect, it, vi } from "vitest";
import { ApiError, NetworkError, createApi, mapErrorResponse, type FetchLike } from "./api";

const json = (body: unknown, init: ResponseInit = {}) =>
  new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
    ...init,
  });

function api(fetchImpl: FetchLike, token?: string) {
  return createApi({ origin: "http://127.0.0.1:7800", token }, fetchImpl);
}

describe("mapErrorResponse", () => {
  it("maps the daemon envelope", () => {
    const err = mapErrorResponse(
      409,
      "Conflict",
      JSON.stringify({ error: { code: "CONFLICT", message: "name taken" } }),
    );
    expect(err).toBeInstanceOf(ApiError);
    expect(err.code).toBe("CONFLICT");
    expect(err.message).toBe("name taken");
    expect(err.status).toBe(409);
  });

  it("keeps git_not_ready, the code for orso's own git still downloading", () => {
    const err = mapErrorResponse(
      503,
      "Service Unavailable",
      '{"error":{"code":"git_not_ready","message":"Git isn\'t ready yet"}}',
    );
    expect([err.code, err.status]).toEqual(["git_not_ready", 503]);
  });

  it("says Downloading Git… for git_not_ready, not the daemon's generic text (F3.3)", () => {
    const err = mapErrorResponse(
      503,
      "Service Unavailable",
      '{"error":{"code":"git_not_ready","message":"Git isn\'t ready yet"}}',
    );
    expect(err.message).toBe("Downloading Git…");
  });

  it("says Downloading Git… when a call made through the client races git's download (F3.3)", async () => {
    const client = api(async () =>
      json({ error: { code: "git_not_ready", message: "Git isn't ready yet" } }, { status: 503 }),
    );
    await expect(client.listChanges("site")).rejects.toMatchObject({
      code: "git_not_ready",
      message: "Downloading Git…",
    });
  });

  it("flags unauthorized errors", () => {
    const err = mapErrorResponse(401, "", '{"error":{"code":"UNAUTH","message":"bad token"}}');
    expect(err.isUnauthorized).toBe(true);
  });

  it("falls back to UNKNOWN for unknown codes and non-JSON bodies", () => {
    expect(mapErrorResponse(500, "Oops", '{"error":{"code":"NOPE","message":"x"}}').code).toBe(
      "UNKNOWN",
    );
    const html = mapErrorResponse(502, "Bad Gateway", "<html>bad gateway</html>");
    expect(html.code).toBe("UNKNOWN");
    expect(html.message).toBe("Bad Gateway");
    expect(mapErrorResponse(503, "", "").message).toBe("HTTP 503");
  });
});

describe("createApi", () => {
  it("sends bearer auth, JSON bodies and unwraps list envelopes", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => json({ projects: [{ id: "a" }] }));
    const projects = await api(fetchMock, "tok").listProjects();
    expect(projects).toEqual([{ id: "a" }]);
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe("http://127.0.0.1:7800/api/projects");
    expect((init!.headers as Record<string, string>).Authorization).toBe("Bearer tok");

    fetchMock.mockResolvedValueOnce(json({ id: "b" }));
    await api(fetchMock).createProject("Site");
    const [, post] = fetchMock.mock.calls[1]!;
    expect(post!.method).toBe("POST");
    expect(post!.body).toBe('{"name":"Site"}');
    expect((post!.headers as Record<string, string>)["Content-Type"]).toBe("application/json");
    expect((post!.headers as Record<string, string>).Authorization).toBeUndefined();
  });

  it("lists templates and creates a project from a named one", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => json({ templates: [{ id: "astro-starter" }] }));
    expect(await api(fetchMock).templates()).toEqual({ templates: [{ id: "astro-starter" }] });
    expect(fetchMock.mock.calls[0]![0]).toBe("http://127.0.0.1:7800/api/templates");

    fetchMock.mockResolvedValueOnce(json({ id: "b" }));
    await api(fetchMock).createProject("Site", "astro-starter");
    const [url, post] = fetchMock.mock.calls[1]!;
    expect(url).toBe("http://127.0.0.1:7800/api/projects");
    expect(post!.method).toBe("POST");
    expect(post!.body).toBe('{"name":"Site","template":"astro-starter"}');
  });

  it("requires confirm on delete", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => json({ deleted: "p" }));
    await api(fetchMock).deleteProject("p1");
    expect(fetchMock.mock.calls[0]![0]).toBe(
      "http://127.0.0.1:7800/api/projects/p1?confirm=true",
    );
    expect(fetchMock.mock.calls[0]![1]!.method).toBe("DELETE");
  });

  it("posts init to set up orso.json", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => json({ id: "p1", devserver: "starting" }));
    await api(fetchMock).initProject("p1");
    expect(fetchMock.mock.calls[0]![0]).toBe("http://127.0.0.1:7800/api/projects/p1/init");
    expect(fetchMock.mock.calls[0]![1]!.method).toBe("POST");
  });

  it("posts init to set up orso.json", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => json({ id: "p1", devserver: "starting" }));
    await api(fetchMock).initProject("p1");
    expect(fetchMock.mock.calls[0]![0]).toBe("http://127.0.0.1:7800/api/projects/p1/init");
    expect(fetchMock.mock.calls[0]![1]!.method).toBe("POST");
  });

  it("reads diffs as text", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => new Response("diff --git a b"));
    expect(await api(fetchMock).checkpointDiff("p", "abc")).toBe("diff --git a b");
  });

  it("reads a review diff with the head it diffed", async () => {
    const fetchMock = vi.fn<FetchLike>(
      async () => new Response("diff --git a b", { headers: { "X-Head-Sha": "abc123" } }),
    );
    expect(await api(fetchMock).reviewDiff("p", 7)).toEqual({ text: "diff --git a b", headSha: "abc123" });
    const bare = vi.fn<FetchLike>(async () => new Response("d"));
    expect(await api(bare).reviewDiff("p", 7)).toEqual({ text: "d", headSha: null });
  });

  it("throws ApiError from the error envelope", async () => {
    const fetchMock = vi.fn<FetchLike>(async () =>
      json({ error: { code: "ENOENT", message: "no such project" } }, { status: 404 }),
    );
    await expect(api(fetchMock).tree("nope")).rejects.toMatchObject({
      name: "ApiError",
      code: "ENOENT",
      status: 404,
      message: "no such project",
    });
  });

  it("throws NetworkError when the daemon cannot be reached", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => {
      throw new TypeError("Failed to fetch");
    });
    const err = await api(fetchMock)
      .health()
      .catch((e: unknown) => e);
    expect(err).toBeInstanceOf(NetworkError);
    expect((err as NetworkError).message).toContain("127.0.0.1:7800");
  });

  it("picks up config changes when given a getter", async () => {
    const cfg = { origin: "http://a.test", token: undefined as string | undefined };
    const fetchMock = vi.fn<FetchLike>(async () => json({ status: "ok", version: "1" }));
    const a = createApi(() => cfg, fetchMock);
    await a.health();
    cfg.origin = "http://b.test";
    cfg.token = "t";
    await a.health();
    expect(fetchMock.mock.calls[0]![0]).toBe("http://a.test/api/health");
    expect(fetchMock.mock.calls[1]![0]).toBe("http://b.test/api/health");
    fetchMock.mockResolvedValueOnce(json({ port: 4999, token: "pt" }));
    await expect(a.previewAccess("my proj")).resolves.toEqual({ port: 4999, token: "pt" });
    expect(fetchMock.mock.calls[2]![0]).toBe("http://b.test/api/projects/my%20proj/preview");
  });

  it("answers a screenshot request with the PNG, or with why there isn't one", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => json({ ok: true }));
    const a = api(fetchMock, "tok");
    const png = new Blob([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], { type: "image/png" });
    await a.answerScreenshot("my proj", "r 1", png);
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe("http://127.0.0.1:7800/api/projects/my%20proj/screenshots/r%201");
    expect(init?.method).toBe("POST");
    expect((init?.headers as Record<string, string>)["Authorization"]).toBe("Bearer tok");
    expect((init?.headers as Record<string, string>)["Content-Type"]).toBe("image/png");
    expect(init?.body).toBe(png);

    await a.answerScreenshot("p", "r2", { error: "The page took too long to capture." });
    const [, failed] = fetchMock.mock.calls[1]!;
    expect((failed?.headers as Record<string, string>)["Content-Type"]).toBe("application/json");
    expect(JSON.parse(failed?.body as string)).toEqual({ error: "The page took too long to capture." });
  });

  it("builds chat routes and auth headers", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => json({ chats: [], running: null }));
    const a = api(fetchMock, "tok");
    await a.listChats("my proj");
    fetchMock.mockResolvedValueOnce(json({ chunks: [], provider: "claude", model: null, running: false }));
    await a.chatHistory("my proj", "c1");
    fetchMock.mockResolvedValueOnce(json({ id: "c2", provider: "claude", live: false, running: false, updatedAt: 0 }));
    await a.createChat("my proj", "claude", "sonnet");
    fetchMock.mockResolvedValueOnce(json({ accepted: true }));
    await a.sendChatMessage("my proj", "c2", "hello");
    fetchMock.mockResolvedValueOnce(json({}));
    await a.stopChat("my proj", "c2");
    expect(fetchMock.mock.calls.map(([url, init]) => `${init!.method} ${url}`)).toEqual([
      "GET http://127.0.0.1:7800/api/chat/my%20proj",
      "GET http://127.0.0.1:7800/api/chat/my%20proj/c1",
      "POST http://127.0.0.1:7800/api/chat/my%20proj",
      "POST http://127.0.0.1:7800/api/chat/my%20proj/c2/message",
      "POST http://127.0.0.1:7800/api/chat/my%20proj/c2/stop",
    ]);
    expect(JSON.parse(fetchMock.mock.calls[2]![1]!.body as string)).toEqual({ provider: "claude", model: "sonnet" });
    expect(JSON.parse(fetchMock.mock.calls[3]![1]!.body as string)).toEqual({ text: "hello" });
    expect(a.attachmentUrl("my proj", "a.png")).toBe(
      "http://127.0.0.1:7800/api/chat/my%20proj/attachments/a.png",
    );
  });

  it("builds sync chat routes", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => json({}));
    const a = api(fetchMock, "tok");
    fetchMock.mockResolvedValueOnce(json({ chatId: "c1" }));
    await expect(a.startSyncChat("my proj", "s1", "claude")).resolves.toEqual({ chatId: "c1" });
    fetchMock.mockResolvedValueOnce(json({ chatId: "c1", phase: "working" }));
    await expect(a.syncChatStatus("my proj", "s1")).resolves.toEqual({ chatId: "c1", phase: "working" });
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));
    await expect(a.endSyncChat("my proj", "s1", "c1")).resolves.toBeUndefined();
    expect(fetchMock.mock.calls.map(([url, init]) => `${init!.method} ${url}`)).toEqual([
      "POST http://127.0.0.1:7800/api/changes/conflicts/s1/sync",
      "GET http://127.0.0.1:7800/api/changes/conflicts/s1/sync?project=my+proj",
      "POST http://127.0.0.1:7800/api/changes/conflicts/s1/sync/c1/end",
    ]);
    expect(JSON.parse(fetchMock.mock.calls[0]![1]!.body as string)).toEqual({
      project: "my proj",
      provider: "claude",
    });
    expect(JSON.parse(fetchMock.mock.calls[2]![1]!.body as string)).toEqual({ project: "my proj" });
  });

  it("accepts the empty 202 body from sending a chat message", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => new Response(null, { status: 202 }));
    await expect(api(fetchMock).sendChatMessage("p", "c1", "hello")).resolves.toBeUndefined();
  });

  it("accepts the empty 204 body from stopping a chat", async () => {
    const fetchMock = vi.fn<FetchLike>(async () => new Response(null, { status: 204 }));
    await expect(api(fetchMock).stopChat("p", "c1")).resolves.toBeUndefined();
  });
});

describe("updateContentEntry", () => {
  const body = { project: "p", collection: "blog", id: "welcome", branch: "content/a", hash: "h1", fields: {}, body: "![A](orso-image:c1)\n" };

  it("sends JSON when the save has no images", async () => {
    const fetchImpl = vi.fn<FetchLike>(async () => json({ id: "welcome" }));
    await api(fetchImpl).updateContentEntry(body);
    const init = fetchImpl.mock.calls[0]![1]!;
    expect((init.headers as Record<string, string>)["Content-Type"]).toBe("application/json");
    expect(JSON.parse(init.body as string)).toEqual(body);
  });

  it("sends multipart with a JSON entry part and one part per image keyed by client ID", async () => {
    const fetchImpl = vi.fn<FetchLike>(async () => json({ id: "welcome" }));
    const file = new Blob([new Uint8Array([1, 2, 3])], { type: "image/png" });
    await api(fetchImpl, "tok").updateContentEntry(body, [{ clientId: "c1", alt: "A", filename: "a.png", file }]);
    const init = fetchImpl.mock.calls[0]![1]!;
    const headers = init.headers as Record<string, string>;
    expect(headers["Content-Type"]).toBeUndefined();
    expect(headers.Authorization).toBe("Bearer tok");
    const form = init.body as FormData;
    expect(JSON.parse(await (form.get("entry") as Blob).text())).toEqual({ ...body, images: [{ clientId: "c1", alt: "A", filename: "a.png" }] });
    const part = form.get("c1") as File;
    expect(part.name).toBe("a.png");
    expect(new Uint8Array(await part.arrayBuffer())).toEqual(new Uint8Array([1, 2, 3]));
  });
});

describe("createContentEntry", () => {
  const body = { project: "p", collection: "blog", slug: "cats", branch: "content/a", fields: {}, body: "![A](orso-image:c1)\n" };

  it("posts JSON without images, and multipart with one part per image otherwise", async () => {
    const fetchImpl = vi.fn<FetchLike>(async () => json({ id: "cats" }));
    await api(fetchImpl).createContentEntry(body);
    await api(fetchImpl).createContentEntry(body, [{ clientId: "c1", alt: "A", filename: "a.png", file: new Blob(["png"]) }]);
    const [plain, withImage] = fetchImpl.mock.calls.map((call) => call[1]!);
    expect([plain!.method, withImage!.method]).toEqual(["POST", "POST"]);
    expect(JSON.parse(plain!.body as string)).toEqual(body);
    const form = withImage!.body as FormData;
    expect(form).toBeInstanceOf(FormData);
    expect(JSON.parse(await (form.get("entry") as Blob).text())).toEqual({ ...body, images: [{ clientId: "c1", alt: "A", filename: "a.png" }] });
    expect(await (form.get("c1") as File).text()).toBe("png");
  });
});

describe("media library", () => {
  it("lists a library folder with paging", async () => {
    const listing = { library: "default", input: "public/uploads", output: "/uploads", path: "", folders: [], files: [], page: 2, perPage: 50, total: 0 };
    const fetchImpl = vi.fn<FetchLike>(async () => json(listing));
    await expect(api(fetchImpl).listMedia("p 1", "default", { path: "sub", page: 2, perPage: 50 })).resolves.toEqual(listing);
    expect(fetchImpl.mock.calls[0]![0]).toBe("http://127.0.0.1:7800/api/projects/p%201/media/default?path=sub&page=2&perPage=50");
    expect(fetchImpl.mock.calls[0]![1]!.method).toBe("GET");
  });

  it("uploads files as multipart with the branch and folder", async () => {
    const fetchImpl = vi.fn<FetchLike>(async () => json({ files: [] }));
    const file = new File([new Uint8Array([1])], "a.png", { type: "image/png" });
    await api(fetchImpl).uploadMedia("p", "default", { branch: "content/a", path: "sub", files: [file] });
    const [url, init] = fetchImpl.mock.calls[0]!;
    expect(url).toBe("http://127.0.0.1:7800/api/projects/p/media/default");
    expect(init!.method).toBe("POST");
    const form = init!.body as FormData;
    expect(form.get("branch")).toBe("content/a");
    expect(form.get("path")).toBe("sub");
    expect((form.getAll("file")[0] as File).name).toBe("a.png");
  });

  it("deletes one file on the change", async () => {
    const fetchImpl = vi.fn<FetchLike>(async () => json({ path: "a.png" }));
    await api(fetchImpl).deleteMedia("p", "default", { branch: "content/a", path: "a.png" });
    const [url, init] = fetchImpl.mock.calls[0]!;
    expect(url).toBe("http://127.0.0.1:7800/api/projects/p/media/default");
    expect(init!.method).toBe("DELETE");
    expect(JSON.parse(init!.body as string)).toEqual({ branch: "content/a", path: "a.png" });
  });
});

describe("Mac app updates", () => {
  it("reads the status, dismisses a version and asks for a restart", async () => {
    const fetchImpl = vi.fn<FetchLike>(async (_url, init) =>
      init?.method === "GET" ? json({ state: "none" })
        : _url.endsWith("/restart") ? new Response(null, { status: 202 })
        : new Response(null, { status: 204 }),
    );
    const client = api(fetchImpl);
    await expect(client.updates()).resolves.toEqual({ state: "none" });
    await client.dismissUpdate("1.2.3");
    await client.restartToUpdate(false);
    expect(fetchImpl.mock.calls.map(([url, init]) => [init?.method, url, init?.body])).toEqual([
      ["GET", "http://127.0.0.1:7800/api/updates", undefined],
      ["POST", "http://127.0.0.1:7800/api/updates/dismiss", '{"version":"1.2.3"}'],
      ["POST", "http://127.0.0.1:7800/api/updates/restart", '{"force":false}'],
    ]);
  });
});
