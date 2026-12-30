// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { FieldDefinition } from "../api/types";
import { inlineLink } from "../pages/phoneRows";
import type { CardTab } from "./cardTabs";
import { ActionBar, CardTabs } from "./PhoneItemCard";

afterEach(cleanup);

function Tabs() {
  const [tab, setTab] = useState<CardTab>("info");
  return <CardTabs tab={tab} onTab={setTab} counts={{ comments: "3" }} panels={{ info: "I", docs: "D", comments: <input aria-label="draft" />, activity: "A" }} />;
}

describe("CardTabs", () => {
  it("names the count apart from the tab and moves with the arrow keys", () => {
    render(<Tabs />);
    const first = screen.getAllByRole("tab")[0];
    if (!first) throw new Error("no tabs");
    expect(screen.getByRole("tab", { name: / 3$/ })).toBeTruthy();
    fireEvent.keyDown(first, { key: "ArrowLeft" });
    expect(screen.getByRole("tab", { selected: true })).toBe(document.activeElement);
    expect(screen.getByRole("tabpanel").textContent).toBe("A");
  });

  it("keeps a draft while another tab is open", () => {
    render(<Tabs />);
    const draft = screen.getByLabelText<HTMLInputElement>("draft");
    fireEvent.change(draft, { target: { value: "half" } });
    fireEvent.click(screen.getByRole("tab", { name: / 3$/ }));
    expect(screen.getByLabelText<HTMLInputElement>("draft").value).toBe("half");
  });
});

describe("ActionBar", () => {
  it("is absent when there is nothing to do", () => {
    const { container } = render(<ActionBar callHref={null} onCall={vi.fn()} />);
    expect(container.innerHTML).toBe("");
  });
});

describe("inlineLink", () => {
  const def = (type: string, name: string) => ({ key: "x", name, type }) as FieldDefinition;
  it("calls numbers, opens addresses, and refuses unsafe ones", () => {
    expect(inlineLink(def("text", "Telefon"), "0515614145")).toEqual({ href: "tel:+994515614145", call: true });
    expect(inlineLink(def("url", "Sayt"), "https://example.com/a")).toEqual({ href: "https://example.com/a", call: false });
    expect(inlineLink(def("url", "Sayt"), "javascript:alert(1)")).toBeNull();
    expect(inlineLink(def("text", "Qeyd"), "0515614145")).toBeNull();
  });
});
