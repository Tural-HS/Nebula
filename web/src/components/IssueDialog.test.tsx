// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";

import type { IssuableTemplate } from "../api/documents";
import { IssueDialog } from "./IssueDialog";

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.open = false;
    this.dispatchEvent(new Event("close"));
  };
});

afterEach(cleanup);

const template: IssuableTemplate = {
  id: "t1", name: "Etibarnamə", project: "ETB", holder_type: "", holder_type_key: "", holder_form_fields: [],
  start: "2026-12-05", months: 3,
};

function setup(t: IssuableTemplate = template) {
  const onIssue = vi.fn();
  render(<IssueDialog template={t} open pending={false} error={null} onClose={() => undefined} onIssue={onIssue} />);
  const end = screen.getByLabelText<HTMLInputElement>(/Bitmə tarixi|End date/);
  const submit = screen.getByRole("button", { name: /^(Yarat|Create)$/, hidden: true });
  return { onIssue, end, submit };
}

describe("IssueDialog (ADR-0134)", () => {
  it("shows the start and defaults the end to the customer's months", () => {
    const { end } = setup();
    expect(screen.getByTestId("issue-start").textContent).toBe("05.12.2026");
    expect(end.value).toBe("2027-03-05");
    expect(screen.getByRole("button", { name: /^3 (ay|months)$/, hidden: true }).getAttribute("aria-pressed")).toBe("true");
  });

  it("sets the end with the duration buttons and issues it", () => {
    const { end, submit, onIssue } = setup();
    fireEvent.click(screen.getByRole("button", { name: /^12 (ay|months)$/, hidden: true }));
    expect(end.value).toBe("2027-12-05");
    fireEvent.click(submit);
    expect(onIssue).toHaveBeenCalledWith("2027-12-05");
  });

  it("takes any end date from the picker, but not one before the start", () => {
    const { end, submit, onIssue } = setup();
    fireEvent.change(end, { target: { value: "2027-01-20" } });
    fireEvent.click(submit);
    expect(onIssue).toHaveBeenLastCalledWith("2027-01-20");
    fireEvent.change(end, { target: { value: "2026-12-01" } });
    expect((submit as HTMLButtonElement).disabled).toBe(true);
  });

  it("defaults to one month without a customer value", () => {
    const { end } = setup({ ...template, months: null });
    expect(end.value).toBe("2027-01-05");
  });
});
