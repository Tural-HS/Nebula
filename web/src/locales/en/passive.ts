// English strings for active / passive items (ADR-0131).
import type { Messages } from "../../i18n/locale";
import { plural } from "../../i18n/plural";

const records = (n: number) => `${String(n)} ${plural("en", n, { one: "record", other: "records" })}`;

export const tps: Messages["passive"] = {
  filter: "State",
  active: "Active",
  archive: "Archive (passive)",
  all: "All",
  chip: (label) => `State: ${label}`,
  badge: "Passive",
  badgeTitle: "Passive: shown in the main table only under the “Archive (passive)” filter, and left out of automation",
  since: (date) => `Passive since ${date}`,
  makePassive: "Make passive",
  makeActive: "Make active",
  titlePassive: (n) => (n === 1 ? "Make passive" : `Make ${records(n)} passive`),
  titleActive: (n) => (n === 1 ? "Make active" : `Make ${records(n)} active`),
  explainPassive:
    "A passive record leaves the main table and shows under the “Archive (passive)” filter. It takes no part in the monthly cycle, reminders, lateness and risk rules, or automatic powers of attorney. Nothing is deleted: you can make it active again at any time.",
  explainActive:
    "The record returns to the main table and to automation. If a payment date has passed, the lateness and risk rules run again.",
  linked: "Linked records in other projects",
  linkedHint: "The ticked ones change at the same time.",
  linkedNone: "No linked records in other projects.",
  linkedLoading: "Looking for linked records…",
  linkedFailed: "Could not load the linked records",
  passiveTag: "passive",
  donePassive: (n) => `${records(n)} made passive`,
  doneActive: (n) => `${records(n)} made active`,
  failed: "Could not change it",
  act: {
    deactivated: "made it passive",
    reactivated: "made it active again",
    linkedFrom: (keys) => `together with ${keys}`,
  },
};
