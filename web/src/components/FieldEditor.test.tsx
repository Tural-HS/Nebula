// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "../api/client";
import type { FieldDefinition } from "../api/types";
import { t } from "../i18n";
import { FieldEditor } from "./FieldEditor";

const def = (type: "select" | "multi_select"): FieldDefinition => ({
  id: "f1", key: "platform", name: "Platforma", type, archived: false,
  options: { choices: [{ id: "ig", label: "Instagram" }] },
});

afterEach(cleanup);

// ADR-0090: a member adds an option while editing and it is picked at once.
describe("FieldEditor add choice", () => {
  it("is hidden without onAddChoice", () => {
    render(<FieldEditor id="x" def={def("multi_select")} value={[]} members={[]} onCommit={vi.fn()} />);
    expect(screen.queryByText(t.newChoice)).toBeNull();
  });

  it("adds to a multi-select and keeps the current picks", async () => {
    const onAdd = vi.fn().mockResolvedValue("tt");
    const onCommit = vi.fn();
    render(<FieldEditor id="x" def={def("multi_select")} value={["ig"]} members={[]} onCommit={onCommit} onAddChoice={onAdd} />);
    fireEvent.click(screen.getByText(t.newChoice));
    const input = screen.getByPlaceholderText(t.newChoicePlaceholder);
    fireEvent.change(input, { target: { value: "  TikTok " } });
    fireEvent.keyDown(input, { key: "Enter" });
    await waitFor(() => { expect(onCommit).toHaveBeenCalledWith(["ig", "tt"]); });
    expect(onAdd).toHaveBeenCalledWith("TikTok");
  });

  it("picks the new option in a select", async () => {
    const onCommit = vi.fn();
    render(<FieldEditor id="x" def={def("select")} value={null} members={[]} onCommit={onCommit} onAddChoice={() => Promise.resolve("tt")} />);
    fireEvent.click(screen.getByText(t.newChoice));
    const input = screen.getByPlaceholderText(t.newChoicePlaceholder);
    fireEvent.change(input, { target: { value: "TikTok" } });
    fireEvent.keyDown(input, { key: "Enter" });
    await waitFor(() => { expect(onCommit).toHaveBeenCalledWith("tt"); });
  });

  it("explains an archived option instead of committing", async () => {
    const onCommit = vi.fn();
    const onAdd = () => Promise.reject(new ApiError(409, "choice_archived", "archived"));
    render(<FieldEditor id="x" def={def("select")} value={null} members={[]} onCommit={onCommit} onAddChoice={onAdd} />);
    fireEvent.click(screen.getByText(t.newChoice));
    const input = screen.getByPlaceholderText(t.newChoicePlaceholder);
    fireEvent.change(input, { target: { value: "TikTok" } });
    fireEvent.keyDown(input, { key: "Enter" });
    expect(await screen.findByText(t.choiceArchived)).toBeTruthy();
    expect(onCommit).not.toHaveBeenCalled();
  });
});
