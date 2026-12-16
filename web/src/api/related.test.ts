import { describe, expect, it } from "vitest";

import { remarkCurrent, type RelatedProject } from "./related";

const strip: RelatedProject[] = [
  { key: "REY", name: "Reyestr", visibility: "workspace", current: true },
  { key: "MAH", name: "Mahiyyət", visibility: "workspace", current: false },
];

describe("remarkCurrent", () => {
  it("keeps the strip and moves the mark to the clicked project", () => {
    expect(remarkCurrent(strip, "MAH")?.map((p) => [p.key, p.current])).toEqual([
      ["REY", false],
      ["MAH", true],
    ]);
  });

  it("gives nothing for a project that is not on the strip", () => {
    expect(remarkCurrent(strip, "XYZ")).toBeUndefined();
    expect(remarkCurrent(undefined, "MAH")).toBeUndefined();
  });
});
