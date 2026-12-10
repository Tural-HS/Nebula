// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";

import { Dialog } from "./ui";

beforeAll(() => {
  // jsdom has no modal dialogs: open/close is all the component needs.
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
    this.open = false;
    this.dispatchEvent(new Event("close"));
  };
});

afterEach(cleanup);

function setup() {
  const onClose = vi.fn();
  render(
    <Dialog open onClose={onClose} title="Sınaq">
      <p>Məzmun</p>
    </Dialog>,
  );
  const dialog = screen.getByRole("dialog", { hidden: true });
  return { onClose, dialog };
}

describe("Dialog", () => {
  it("closes on a click on the backdrop", () => {
    const { onClose, dialog } = setup();
    fireEvent.mouseDown(dialog);
    fireEvent.click(dialog);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("stays open on a click inside", () => {
    const { onClose } = setup();
    const inside = screen.getByText("Məzmun");
    fireEvent.mouseDown(inside);
    fireEvent.click(inside);
    expect(onClose).not.toHaveBeenCalled();
  });

  it("stays open when a press inside is released on the backdrop", () => {
    const { onClose, dialog } = setup();
    fireEvent.mouseDown(screen.getByText("Məzmun"));
    fireEvent.click(dialog);
    expect(onClose).not.toHaveBeenCalled();
  });

  it("has a close button", () => {
    const { onClose } = setup();
    fireEvent.click(screen.getByRole("button", { hidden: true, name: "Bağla" }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
