// @vitest-environment jsdom
// Editing a table cell on a phone (ADR-0154).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import type { FieldDefinition, Item } from "../api/types";
import { ToastProvider } from "../components/toast";
import { t } from "../i18n";
import { tc } from "../i18n-calendar";
import { tm } from "../i18n-mobile";
import type { InlineKind } from "../lib/inline";
import { CellSheet } from "./CellSheet";

const item: Item = {
  id: "i1", key: "QA-1", number: 1, project_id: "p", type: { id: "t1", key: "task", name: "İş" }, status: { id: "s", name: "Açıq", category: "todo" },
  title: "Nümunə", description: null, assignee_id: null, reporter_id: null, fields: { balance: 300, paid: null }, due_date: null, overdue: false,
  version: 4, created_at: "2026-12-14T08:00:00Z", updated_at: "2026-12-14T08:00:00Z",
};
const field = (key: string, type: FieldDefinition["type"]): [string, FieldDefinition] => [key, { id: key, key, name: key, type, archived: false, options: {} }];
const fields = new Map([field("balance", "number"), field("paid", "boolean")]);

const commit = vi.fn();
const onClose = vi.fn();
const onNext = vi.fn();
const open = (col: string, kind: InlineKind) => render(
  <QueryClientProvider client={new QueryClient()}><ToastProvider>
    <CellSheet item={item} col={`field.${col}`} kind={kind} label={col} fields={fields} onClose={onClose} onNext={onNext}
      edit={{ ws: "w", project: "QA", today: "2026-12-30", assignable: [], commit }} />
  </ToastProvider></QueryClientProvider>,
);

beforeEach(() => {
  vi.clearAllMocks();
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) { this.open = false; };
});
afterEach(cleanup);

it("saves a typed value and goes on to the next row", () => {
  open("balance", "number");
  fireEvent.change(screen.getByRole("textbox", { name: "balance" }), { target: { value: "125,5" } });
  fireEvent.click(screen.getByRole("button", { name: tm.cell.saveNext }));
  expect(commit).toHaveBeenCalledWith(item, { fields: { balance: 125.5 } }, expect.objectContaining({ fields: { balance: 125.5, paid: null } }));
  expect(onNext).toHaveBeenCalledOnce();
  expect(onClose).not.toHaveBeenCalled();
});

it("keeps the sheet open and says why when the value is not a number", () => {
  open("balance", "number");
  fireEvent.change(screen.getByRole("textbox", { name: "balance" }), { target: { value: "abc" } });
  fireEvent.click(screen.getByRole("button", { name: t.save }));
  expect(screen.getByRole("alert").textContent).toBe(tc.invalidNumber("balance"));
  expect(commit).not.toHaveBeenCalled();
  expect(onClose).not.toHaveBeenCalled();
});

it("sends nothing for an unchanged value", () => {
  open("balance", "number");
  fireEvent.click(screen.getByRole("button", { name: t.save }));
  expect(commit).not.toHaveBeenCalled();
  expect(onClose).toHaveBeenCalledOnce();
});

it("asks yes or no for a checkbox instead of toggling it", () => {
  open("paid", "boolean");
  expect(commit).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: t.yes }));
  expect(commit).toHaveBeenCalledWith(item, { fields: { paid: true } }, expect.anything());
  expect(onClose).toHaveBeenCalledOnce();
});
