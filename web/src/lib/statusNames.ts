// Statuses by name across item types. Every item type has its own workflow,
// so one project can hold two statuses both named "Aktiv" (a lease and a
// driver card in one register). Lists that span types show each name once;
// a choice by name then means each item's own status of that name.
import type { Item, ItemType, Status } from "../api/types";

/** One status name and every status id that carries it, in first-seen order. */
export interface StatusGroup {
  name: string;
  ids: string[];
}

// Workflow status names are unique per workflow, ignoring case (server).
const nameKey = (name: string) => name.trim().toLocaleLowerCase();

/** Statuses merged by name; the first spelling and position win. */
export function statusGroups(statuses: readonly Status[]): StatusGroup[] {
  const byName = new Map<string, StatusGroup>();
  for (const s of statuses) {
    const g = byName.get(nameKey(s.name));
    if (!g) byName.set(nameKey(s.name), { name: s.name, ids: [s.id] });
    else if (!g.ids.includes(s.id)) g.ids.push(s.id);
  }
  return [...byName.values()];
}

/** Groups with at least one of their ids in a status filter. */
export function pickedGroups(groups: readonly StatusGroup[], filter: readonly string[]): StatusGroup[] {
  const on = new Set(filter);
  return groups.filter((g) => g.ids.some((id) => on.has(id)));
}

/** The status filter for the given groups: every id of each. */
export function groupIds(groups: readonly StatusGroup[]): string[] {
  return [...new Set(groups.flatMap((g) => g.ids))];
}

/**
 * Status names every selected item's type has, each once, in the workflow
 * order of the first selected item's type. Empty when the selection shares
 * no status name, or a type is unknown to the page.
 */
export function commonStatusNames(types: readonly ItemType[], selected: readonly Item[]): string[] {
  const byId = new Map(types.map((ty) => [ty.id, ty]));
  const used = [...new Set(selected.map((it) => it.type.id))].map((id) => byId.get(id));
  const first = used[0];
  if (!first || used.some((ty) => ty === undefined)) return [];
  const rest = used.slice(1).map((ty) => new Set((ty?.statuses ?? []).map((s) => nameKey(s.name))));
  const seen = new Set<string>();
  const out: string[] = [];
  for (const s of first.statuses) {
    const k = nameKey(s.name);
    if (seen.has(k) || !rest.every((names) => names.has(k))) continue;
    seen.add(k);
    out.push(s.name);
  }
  return out;
}

/**
 * Each selected item's own status with the given name (item number → status
 * id), or null when some item's type has no status of that name.
 */
export function statusByName(types: readonly ItemType[], selected: readonly Item[], name: string): Map<number, string> | null {
  const byId = new Map(types.map((ty) => [ty.id, ty]));
  const k = nameKey(name);
  const out = new Map<number, string>();
  for (const it of selected) {
    const st = byId.get(it.type.id)?.statuses.find((s) => nameKey(s.name) === k);
    if (!st) return null;
    out.set(it.number, st.id);
  }
  return out;
}
