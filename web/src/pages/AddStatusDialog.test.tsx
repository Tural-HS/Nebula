// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";

import { ApiError } from "../api/client";
import { ToastProvider } from "../components/toast";
import { t } from "../i18n";
import { AddStatusDialog } from "./InlineCell";

beforeAll(() => {
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) { this.open = false; };
});
afterEach(cleanup);

// ADR-0138: an admin adds a status from the table and it is picked at once.
describe("AddStatusDialog", () => {
  const show = (onAdd = vi.fn(), onAdded = vi.fn(), onCancel = vi.fn()) => {
    render(<ToastProvider><AddStatusDialog onAdd={onAdd} onAdded={onAdded} onCancel={onCancel} /></ToastProvider>);
    return { onAdd, onAdded, onCancel };
  };

  it("adds with the chosen group and selects it", async () => {
    const st = { id: "s9", name: "Dizayn", category: "todo" as const };
    const { onAdd, onAdded } = show(vi.fn().mockResolvedValue(st));
    const add = screen.getByRole("button", { name: t.newStatusAdd, hidden: true });
    expect((add as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(screen.getByLabelText(t.newStatusName), { target: { value: " Dizayn " } });
    fireEvent.change(screen.getByLabelText(t.newStatusGroup), { target: { value: "todo" } });
    fireEvent.click(add);
    await waitFor(() => { expect(onAdded).toHaveBeenCalledWith(st); });
    expect(onAdd).toHaveBeenCalledWith("Dizayn", "todo");
  });

  it("defaults to in progress and keeps the dialog on an error", async () => {
    const { onAdd, onAdded } = show(vi.fn().mockRejectedValue(new ApiError(409, "status_name_taken", "taken")));
    fireEvent.change(screen.getByLabelText(t.newStatusName), { target: { value: "Plan" } });
    fireEvent.click(screen.getByRole("button", { name: t.newStatusAdd, hidden: true }));
    await waitFor(() => { expect(onAdd).toHaveBeenCalledWith("Plan", "in_progress"); });
    expect(onAdded).not.toHaveBeenCalled();
    expect(screen.getByLabelText<HTMLInputElement>(t.newStatusName).value).toBe("Plan");
  });
});
