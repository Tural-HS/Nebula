import { describe, expect, it } from "vitest";

import type { Item, ItemType, Status, StatusCategory } from "../api/types";
import { commonStatusNames, groupIds, pickedGroups, statusByName, statusGroups } from "./statusNames";

const st = (id: string, name: string, category: StatusCategory = "todo"): Status => ({ id, name, category });

// A register with lease cards and driver cards: both workflows have "Aktiv".
const lease: ItemType = {
  id: "t-lease", key: "lizinq", name: "Lizinq", icon: null, workflow_id: "wf-lease", fields: [], card_only: false,
  statuses: [st("l-new", "Yeni"), st("l-active", "Aktiv", "in_progress"), st("l-closed", "Bağlandı", "done"), st("l-del", "Silindi", "canceled")],
};
const driver: ItemType = {
  id: "t-driver", key: "surucu", name: "Sürücü", icon: null, workflow_id: "wf-driver", fields: [], card_only: true,
  statuses: [st("d-active", "Aktiv"), st("d-del", "silindi", "canceled"), st("d-gone", "Getdi", "done")],
};
const other: ItemType = {
  id: "t-other", key: "task", name: "Task", icon: null, workflow_id: "wf-task", fields: [], card_only: false,
  statuses: [st("o-todo", "To Do")],
};
const types = [lease, driver, other];

const item = (number: number, ty: ItemType): Item =>
  ({ number, version: 1, type: { id: ty.id, key: ty.key, name: ty.name }, status: ty.statuses[0] }) as unknown as Item;

describe("commonStatusNames", () => {
  it("lists one type's statuses in workflow order", () => {
    expect(commonStatusNames(types, [item(1, lease), item(2, lease)])).toEqual(["Yeni", "Aktiv", "Bağlandı", "Silindi"]);
  });

  it("keeps only names every selected type has, each once, in the first type's order", () => {
    // Two "Aktiv" statuses (one per workflow) show as one entry; case does not split a name.
    expect(commonStatusNames(types, [item(1, lease), item(2, driver), item(3, lease)])).toEqual(["Aktiv", "Silindi"]);
    expect(commonStatusNames(types, [item(2, driver), item(1, lease)])).toEqual(["Aktiv", "silindi"]);
  });

  it("is empty when the selection shares no status or a type is unknown", () => {
    expect(commonStatusNames(types, [item(1, lease), item(3, other)])).toEqual([]);
    expect(commonStatusNames([lease], [item(1, lease), item(2, driver)])).toEqual([]);
    expect(commonStatusNames(types, [])).toEqual([]);
  });
});

describe("statusByName", () => {
  it("gives each item its own type's status of that name", () => {
    const got = statusByName(types, [item(1, lease), item(2, driver), item(3, lease)], "Aktiv");
    expect(got && Object.fromEntries(got)).toEqual({ 1: "l-active", 2: "d-active", 3: "l-active" });
    expect(Object.fromEntries(statusByName(types, [item(1, lease), item(2, driver)], "SİLİNDİ".toLocaleLowerCase()) ?? [])).toEqual({});
    const del = statusByName(types, [item(1, lease), item(2, driver)], "silindi");
    expect(del && Object.fromEntries(del)).toEqual({ 1: "l-del", 2: "d-del" });
  });

  it("is null when some item's type lacks the name", () => {
    expect(statusByName(types, [item(1, lease), item(2, driver)], "Yeni")).toBeNull();
  });
});

describe("statusGroups", () => {
  const all = types.flatMap((ty) => ty.statuses);

  it("merges statuses by name, first spelling and position kept", () => {
    expect(statusGroups(all).map((g) => [g.name, g.ids])).toEqual([
      ["Yeni", ["l-new"]],
      ["Aktiv", ["l-active", "d-active"]],
      ["Bağlandı", ["l-closed"]],
      ["Silindi", ["l-del", "d-del"]],
      ["Getdi", ["d-gone"]],
      ["To Do", ["o-todo"]],
    ]);
    expect(statusGroups([...all, ...all])).toEqual(statusGroups(all));
  });

  it("maps a status filter to names and back", () => {
    const groups = statusGroups(all);
    // A filter saved with only one of the two "Aktiv" ids still shows "Aktiv" as picked.
    expect(pickedGroups(groups, ["d-active", "o-todo"]).map((g) => g.name)).toEqual(["Aktiv", "To Do"]);
    expect(groupIds(pickedGroups(groups, ["d-active"]))).toEqual(["l-active", "d-active"]);
    expect(pickedGroups(groups, [])).toEqual([]);
  });
});
