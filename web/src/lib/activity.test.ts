import { describe as suite, expect, it } from "vitest";

import type { Activity } from "../api/types";
import { actorName, describe } from "./activity";

const lookup = {
  status: (id: string) => ({ s1: "To Do", s2: "Done" })[id],
  person: (id: string) => ({ u1: "Bob" })[id],
  field: (key: string) => ({ severity: "Severity" })[key],
};

function act(action: string, data: Record<string, unknown> = {}, extra: Partial<Activity> = {}): Activity {
  return {
    id: 1, action, entity_type: "item", entity_id: "i", actor: { id: "u9", display_name: "Carol" },
    source: "user", automation_rule_id: null, data, occurred_at: "2026-11-23T10:00:00Z", ...extra,
  };
}

suite("describe", () => {
  it("renders active / passive changes, with the items they came with (ADR-0131)", () => {
    expect(describe(act("item.deactivated"), lookup)).toEqual([{ text: "passiv etdi" }]);
    expect(describe(act("item.reactivated", { linked_from: ["REY-2", 3] }), lookup)).toEqual([{ text: "yenidən aktiv etdi (REY-2 ilə birlikdə)" }]);
  });

  it("renders a reverted payment and a corrected late history (ADR-0135)", () => {
    expect(describe(act("item.payment_reverted", { restored: ["RSK-3"], cancelled_documents: [] }), lookup)).toEqual([
      { text: "ödənişi geri aldı (bərpa edildi: RSK-3)" },
    ]);
    expect(describe(act("item.payment_reverted", {}), lookup)).toEqual([{ text: "ödənişi geri aldı" }]);
    expect(describe(act("item.late_history_corrected"), lookup)).toEqual([{ text: "gecikmə tarixçəsini düzəltdi" }]);
  });

  it("renders form submissions and messages to the requester (ADR-0032)", () => {
    expect(describe(act("item.created", { form_id: "f1", key: "OPS-1" }), lookup)).toEqual([{ text: "tapşırığı formadan yaratdı" }]);
    expect(describe(act("item.created", { key: "OPS-1" }), lookup)[0]?.text).not.toBe("tapşırığı formadan yaratdı");
    expect(describe(act("request.message_set", { message: { from: null, to: "Ödənildi" } }), lookup)).toEqual([
      { text: "tələb edənə mesaj yazdı" }, { text: "“Ödənildi”" },
    ]);
    expect(describe(act("request.message_set", { message: { from: "x", to: null } }), lookup)).toEqual([{ text: "tələb edənə mesajı sildi" }]);
  });

  it("renders the approval trail (ADR-0026)", () => {
    expect(describe(act("approval.requested", { from_status_id: "s1", to_status_id: "s2", comment: "Qəbz var" }), lookup)).toEqual([
      { text: "təsdiq istədi", from: "To Do", to: "Done" },
      { text: "“Qəbz var”" },
    ]);
    expect(describe(act("approval.approved", { approvals: 1, min_approvals: 2, comment: null }), lookup)).toEqual([{ text: "təsdiqlədi (1/2)" }]);
    expect(describe(act("approval.rejected", { reason: "Məbləğ səhvdir" }), lookup)).toEqual([
      { text: "təsdiq sorğusunu rədd etdi" },
      { text: "“Məbləğ səhvdir”" },
    ]);
    expect(describe(act("approval.applied", { to_status_id: "s2" }), lookup)).toEqual([{ text: "təsdiq tamamlandı, status dəyişdi", to: "Done" }]);
  });

  it("renders link events with the other item's current key (ADR-0028)", () => {
    expect(describe(act("link.added", { type: "blocked_by", other_item_id: "x", other_item: { key: "OPS-4", title: "T" } }), lookup)).toEqual([
      { text: "əlaqə əlavə etdi: bloklanır OPS-4" },
    ]);
    expect(describe(act("link.removed", { type: "relates", other_item_id: "x", other_item: { key: "QA-2" } }), lookup)).toEqual([
      { text: "əlaqəni sildi: əlaqəlidir QA-2" },
    ]);
    expect(describe(act("link.removed", { type: "relates", other_item_id: "x", reason: "item_deleted", other_item: { key: "QA-2" } }), lookup)).toEqual([
      { text: "QA-2 silindiyi üçün əlaqə silindi" },
    ]);
    expect(describe(act("link.added", { type: "nonsense" }), lookup)).toEqual([{ text: "əlaqə əlavə etdi: ? ?" }]);
    expect(describe(act("item.restored", { deleted_at: "2026-12-14T10:00:00Z" }), lookup)).toEqual([{ text: "tapşırığı bərpa etdi" }]);
  });

  it("renders a parent change with item keys (ADR-0021)", () => {
    expect(describe(act("item.updated", { changes: { parent: { from: "OPS-1", to: null } } }), lookup)).toEqual([
      { text: "əsas tapşırığı dəyişdi", from: "OPS-1", to: "—" },
    ]);
  });

  it("renders each change of an update", () => {
    const lines = describe(
      act("item.updated", {
        changes: {
          title: { from: "Old", to: "New" },
          status_id: { from: "s1", to: "s2" },
          assignee_id: { from: null, to: "u1" },
          "fields.severity": { from: "c1", to: "c2" },
          description: { from: "a", to: "b" },
        },
      }),
      lookup,
    );
    expect(lines).toEqual([
      { text: "başlığı dəyişdi", from: "Old", to: "New" },
      { text: "statusu dəyişdi", from: "To Do", to: "Done" },
      { text: "icraçını dəyişdi", from: "Təyin edilməyib", to: "Bob" },
      { text: '"Severity" sahəsini dəyişdi' },
      { text: "təsviri yenilədi" },
    ]);
  });

  it("handles unknown references and actions without crashing", () => {
    expect(describe(act("item.updated", { changes: { status_id: { from: "gone", to: "s2" } } }), lookup)[0]?.from).toBe("?");
    expect(describe(act("something.new"), lookup)).toEqual([{ text: "something.new" }]);
    expect(describe(act("item.updated", {}), lookup)).toEqual([{ text: "item.updated" }]);
  });

  it("covers lifecycle and comment events", () => {
    expect(describe(act("item.created"), lookup)[0]?.text).toBe("tapşırığı yaratdı");
    expect(describe(act("comment.created"), lookup)[0]?.text).toBe("şərh yazdı");
  });
});

suite("actorName", () => {
  it("names automation and unknown actors", () => {
    expect(actorName(act("x"))).toBe("Carol");
    expect(actorName(act("x", {}, { actor: null, source: "automation" }))).toBe("Avtomatlaşdırma");
    expect(actorName(act("x", {}, { actor: null, source: "system" }))).toBe("Sistem");
    expect(actorName(act("x", {}, { actor: null, source: "user" }))).toBe("Kimsə"); // deleted user
  });
});

suite("due dates and overdue events", () => {
  it("shows due date changes as calendar dates", () => {
    const lines = describe(act("item.updated", { changes: { due_date: { from: null, to: "2026-11-20" } } }), lookup);
    expect(lines).toEqual([{ text: "son tarixi dəyişdi", from: "—", to: "20 noy 2026" }]);
  });
  it("describes the scheduler's overdue event, attributed to the system", () => {
    const a = act("item.overdue", { days_overdue: 3 }, { source: "system", actor: null });
    expect(describe(a, lookup)).toEqual([{ text: "son tarixi keçdi (3 gün gecikir)" }]);
    expect(actorName(a)).toBe("Sistem");
  });
  it("describes the late-past-grace event with the grace (ADR-0120)", () => {
    const a = act("item.late", { days_overdue: 4, grace_days: 3 }, { source: "system", actor: null });
    expect(describe(a, lookup)).toEqual([{ text: "3 günlük güzəşt bitdi (4 gün gecikir)" }]);
  });
});
