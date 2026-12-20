// The admins' history of changes (ADR-0147): stored values as people read them.
import { describe, expect, it } from "vitest";

import type { FieldDefinition } from "../../api/types";
import { ta } from "../../i18n-admin";
import { show } from "../../lib/changes";

const fields = new Map<string, FieldDefinition>([
  ["kind", { id: "f1", key: "kind", name: "Növ", type: "select", options: { choices: [{ id: "c1", label: "KASKO" }] }, archived: false }],
]);

describe("show", () => {
  it("reads yes/no, choices, dates and empty values", () => {
    expect(show({ key: "fields.paid", from: false, to: true }, "to", fields)).toBe(ta.changes.yes);
    expect(show({ key: "fields.paid", from: false, to: true }, "from", fields)).toBe(ta.changes.no);
    expect(show({ key: "fields.kind", from: null, to: "c1" }, "to", fields)).toBe("KASKO");
    expect(show({ key: "fields.kind", from: null, to: "c1" }, "from", fields)).toBe("—");
    expect(show({ key: "status_id", from: "Görüləcək", to: "Tamamlandı" }, "to", fields)).toBe("Tamamlandı");
    expect(show({ key: "due_date", from: null, to: "2026-12-20" }, "to", fields)).not.toBe("2026-12-20");
  });
});
