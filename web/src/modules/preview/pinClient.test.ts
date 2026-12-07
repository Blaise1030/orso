import { describe, expect, it, vi } from "vitest";
import { ApiError, NetworkError } from "@/infrastructure";
import { createPinClient, type NewCanvasPin } from "./pinClient";

const body: NewCanvasPin = {
  path: "/pricing",
  device: "desktop",
  selector: "body > h1",
  file: "src/pages/pricing.astro",
  loc: "4:3",
  fx: 0.25,
  fy: 0.5,
  x: 120,
  y: 80,
  sessionId: "chat-1",
  note: "make this bigger",
};
const saved = { ...body, number: 1, createdAt: 5, resolved: false };

const reply = (status: number, json: unknown) =>
  vi.fn(async () => new Response(JSON.stringify(json), { status }));

describe("pin client", () => {
  it("posts the pin to the project's pins route with the daemon's token and returns the saved pin", async () => {
    const fetchImpl = reply(201, saved);
    const client = createPinClient(() => ({ origin: "http://127.0.0.1:7800", token: "tok" }), fetchImpl);

    await expect(client.create("site-1", body)).resolves.toEqual(saved);

    const [url, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("http://127.0.0.1:7800/api/projects/site-1/pins");
    expect(init.method).toBe("POST");
    expect((init.headers as Record<string, string>).Authorization).toBe("Bearer tok");
    expect((init.headers as Record<string, string>)["Content-Type"]).toBe("application/json");
    expect(JSON.parse(init.body as string)).toEqual(body);
  });

  it("lists a project's pins", async () => {
    const fetchImpl = reply(200, { pins: [saved] });
    const client = createPinClient(() => ({ origin: "http://127.0.0.1:7800" }), fetchImpl);

    await expect(client.list("site 1")).resolves.toEqual([saved]);

    const [url, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("http://127.0.0.1:7800/api/projects/site%201/pins");
    expect(init.method).toBe("GET");
    expect((init.headers as Record<string, string>).Authorization).toBeUndefined();
  });

  it("deletes one pin by its number", async () => {
    const fetchImpl = reply(200, { deleted: 3 });
    const client = createPinClient(() => ({ origin: "http://127.0.0.1:7800", token: "tok" }), fetchImpl);

    await client.remove("site 1", 3);

    const [url, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("http://127.0.0.1:7800/api/projects/site%201/pins/3");
    expect(init.method).toBe("DELETE");
    expect((init.headers as Record<string, string>).Authorization).toBe("Bearer tok");
  });

  it("F4.1: resolving or reopening a pin PATCHes only the resolved flag and returns the updated pin", async () => {
    const fetchImpl = reply(200, { ...saved, resolved: true });
    const client = createPinClient(() => ({ origin: "http://127.0.0.1:7800", token: "tok" }), fetchImpl);

    await expect(client.setResolved("site-1", 1, true)).resolves.toEqual({ ...saved, resolved: true });

    const [url, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("http://127.0.0.1:7800/api/projects/site-1/pins/1");
    expect(init.method).toBe("PATCH");
    expect(JSON.parse(init.body as string)).toEqual({ resolved: true });
    await client.setResolved("site-1", 1, false);
    expect(JSON.parse((fetchImpl.mock.calls[1] as unknown as [string, RequestInit])[1].body as string)).toEqual({ resolved: false });
  });

  it("turns the daemon's error envelope into an ApiError with its message", async () => {
    const fetchImpl = reply(500, { error: { code: "EIO", message: "saving the pin failed: disk full" } });
    const client = createPinClient(() => ({ origin: "http://d" }), fetchImpl);

    const err = await client.create("site-1", body).catch((e) => e);

    expect(err).toBeInstanceOf(ApiError);
    expect(err.message).toBe("saving the pin failed: disk full");
    expect(err.status).toBe(500);
  });

  it("says the daemon can't be reached when the request itself fails", async () => {
    const client = createPinClient(
      () => ({ origin: "http://d" }),
      vi.fn(async () => {
        throw new TypeError("Failed to fetch");
      }),
    );

    await expect(client.create("site-1", body)).rejects.toBeInstanceOf(NetworkError);
  });
});
