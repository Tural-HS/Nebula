import { describe, expect, it } from "vitest";

import type { NotificationKind } from "../api/notifications";
import { tpush as az } from "../locales/az/push";
import { tpush as en } from "../locales/en/push";
import { tpush as ru } from "../locales/ru/push";
import { tpush as tr } from "../locales/tr/push";
import { describePush, safePath } from "./payload";

const origin = "https://nebula.test";

// Compile-time: a new notification kind needs a lock-screen text in every language.
const complete: Record<NotificationKind, string>[] = [az.kinds, en.kinds, ru.kinds, tr.kinds];

describe("describePush", () => {
  it("says what happened and on which key, in the device's language", () => {
    expect(describePush({ id: 7, kind: "assigned", key: "QA-12", url: "/w/a/p/QA?item=12", unread: 3, locale: "en" }, origin)).toEqual({
      title: "Assigned to you", body: "QA-12", tag: "nebula-7", url: "/w/a/p/QA?item=12", id: 7, unread: 3,
    });
    expect(complete.every((k) => Object.values(k).every((v) => v.length > 0))).toBe(true);
  });

  it("sums up a burst", () => {
    expect(describePush({ count: 12, url: "/", unread: 12, locale: "az" }, origin)).toMatchObject({ title: "12 yeni bildiriş", url: "/", id: null });
  });

  it("always has something to show", () => {
    for (const bad of [null, undefined, "x", {}, { kind: "constructor", locale: "__proto__" }, { kind: "from_a_newer_server", locale: "az" }]) {
      expect(describePush(bad, origin)).toMatchObject({ title: az.one, body: az.openBell, url: "/" });
    }
  });
});

describe("safePath", () => {
  it("never leaves the site", () => {
    expect(safePath("/w/a?item=1", origin)).toBe("/w/a?item=1");
    for (const bad of ["https://evil.test/", "//evil.test/x", "/\\evil.test", "javascript:alert(1)", 5, undefined]) {
      expect(safePath(bad, origin)).toBe("/");
    }
  });
});
