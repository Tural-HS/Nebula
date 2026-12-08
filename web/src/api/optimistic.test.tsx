// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useOptimisticUpdate } from "./bulk";
import type { Item } from "./types";

// UI audit: two quick inline edits on one row must not send the same old
// version (the second came back as "someone else changed it").
const item = { id: "i1", number: 1, version: 3, fields: {} } as unknown as Item;

afterEach(() => { vi.unstubAllGlobals(); });

describe("useOptimisticUpdate", () => {
  it("runs edits one after another, each with the newest version", async () => {
    const sent: number[] = [];
    let release: (() => void) | undefined;
    vi.stubGlobal("fetch", vi.fn((_url: string, init: RequestInit) => {
      const body = JSON.parse(init.body as string) as { version: number };
      sent.push(body.version);
      const reply = () => new Response(JSON.stringify({ ...item, version: body.version + 1 }), { status: 200, headers: { "Content-Type": "application/json" } });
      if (sent.length === 1) return new Promise<Response>((r) => { release = () => { r(reply()); }; });
      return Promise.resolve(reply());
    }));
    const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
    const { result } = renderHook(() => useOptimisticUpdate("acme", "P"), { wrapper });

    act(() => {
      result.current.mutate({ item, patch: { title: "a" }, optimistic: item });
      result.current.mutate({ item, patch: { title: "b" }, optimistic: item }); // still the list's old item
    });
    await waitFor(() => { expect(sent).toEqual([3]); }); // the second waits for the first
    act(() => { release?.(); });
    await waitFor(() => { expect(sent).toEqual([3, 4]); });
  });
});
