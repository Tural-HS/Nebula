// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { PeriodCell } from "../api/hooks";
import type { FieldDefinition } from "../api/types";
import { NextPeriodValue, PeriodValue } from "./PeriodYears";

// Synthetic data only.
const def = (key: string, type: string) => ({ id: key, key, name: key, type, options: {}, archived: false }) as unknown as FieldDefinition;
const fields = new Map([["sum", def("sum", "number")], ["end", def("end", "date")]]);
const c = { row: 1, year: 1, group: "g", project_key: "POL", number: 7, category: "done", version: 1, fields: { sum: 39400, end: "2026-12-04" } } as PeriodCell;

afterEach(cleanup);

describe("year cells", () => {
  it.each([true, false])("align like the row's own cells: numbers right, the rest left (editable: %s)", (canEdit) => {
    render(<>{["sum", "end"].map((k) => <PeriodValue key={k} c={c} fieldKey={k} fields={fields} members={new Map()} canEdit={canEdit} watch={undefined} onSave={vi.fn()} />)}</>);
    const [sum, end] = [...document.querySelectorAll("[data-period]")];
    expect(sum?.className).toContain("text-right");
    expect(end?.className).toContain("text-left");
  });
  it("aligns the empty next year the same way", () => {
    render(<NextPeriodValue def={fields.get("sum")} members={new Map()} canStart onStart={vi.fn()} />);
    expect(screen.getByRole("button").className).toContain("text-right");
  });
});
