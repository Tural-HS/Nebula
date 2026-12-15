import type { APIResponse } from "@playwright/test";

import { apiAs, authFile, expect, seedWorkspace, test, zip, type Seed } from "./fixtures";

// A customer's own power of attorney period (ADR-0134): the lease's
// "Etibarnamə müddəti" sets the default; issuing by hand opens a dialog with
// the start, 1 / 3 / 6 / 12 month buttons and a date picker for the end.
// Synthetic people and numbers only.

test.use({ storageState: authFile("alice") });

let seed: Seed;

const template = zip({
  "[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
  "word/document.xml": `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="w"><w:body>` +
    `<w:p><w:r><w:t>{{title | upper}}: {{field.valid_from}} – {{field.valid_until}}</w:t></w:r></w:p></w:body></w:document>`,
});

/** YYYY-MM-DD plus months, clamped to the month's end (as the server). */
function addMonths(day: string, months: number): string {
  const [y, m, d] = day.split("-").map(Number) as [number, number, number];
  const first = new Date(Date.UTC(y, m - 1 + months, 1));
  const last = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate();
  return new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth(), Math.min(d, last))).toISOString().slice(0, 10);
}

const paper = (day: string) => day.split("-").reverse().join(".");

test.beforeAll(async () => {
  seed = await seedWorkspace("member");
  const alice = await apiAs("alice");
  const ws = `workspaces/${seed.ws}`;
  const ok = async (p: Promise<APIResponse>, want: number) => {
    const r = await p;
    expect(r.status(), await r.text()).toBe(want);
    return r;
  };
  for (const [key, type] of [["valid_from", "date"], ["valid_until", "date"]]) {
    await ok(alice.post(`${ws}/fields`, { data: { key, name: key, type } }), 201);
  }
  const sel = (await (await ok(alice.post(`${ws}/fields`, { data: { key: "poa_months", name: "Etibarnamə müddəti", type: "select",
    options: { choices: ["1 ay", "3 ay", "6 ay", "12 ay"].map((label) => ({ label })) } } }), 201)).json()) as
    { options: { choices: { id: string; label: string }[] } };
  const three = sel.options.choices.find((c) => c.label === "3 ay")?.id;
  const types = (await (await alice.get(`${ws}/item-types`)).json()) as { item_types: { key: string; workflow_id: string }[] };
  const wf = types.item_types.find((x) => x.key === "task")?.workflow_id;
  await ok(alice.post(`${ws}/item-types`, { data: { key: "poa", name: "Etibarnamə", workflow_id: wf } }), 201);
  await ok(alice.put(`${ws}/item-types/task/fields/poa_months`, { data: { required: false } }), 200);
  for (const k of ["valid_from", "valid_until"]) await ok(alice.put(`${ws}/item-types/poa/fields/${k}`, { data: { required: false } }), 200);
  await ok(alice.post(`${ws}/projects`, { data: { key: "ETB", name: "Etibarnamələr" } }), 201);
  const config = { name: "Etibarnamə", project: "ETB", source_project: seed.project, type_key: "poa", start_field: "valid_from",
    end_field: "valid_until", valid_months: 1, months_field: "poa_months" };
  await ok(alice.post(`${ws}/document-templates`, {
    multipart: { config: JSON.stringify(config), file: { name: "poa.docx", mimeType: "application/octet-stream", buffer: template } },
  }), 201);
  await ok(alice.post(`${ws}/projects/${seed.project}/items`, { data: { title: "Müştəri Üç", fields: { poa_months: three } } }), 201);
  await alice.dispose();
});

test("issuing by hand: the customer's 3 months by default, buttons and a free end date", async ({ page }) => {
  await page.goto(seed.url + "?item=1");
  await page.getByRole("button", { name: "Etibarnamə yarat" }).click();
  const dialog = page.getByRole("dialog", { name: "Etibarnamə" });
  const startText = (await dialog.getByTestId("issue-start").textContent()) ?? "";
  const start = startText.split(".").reverse().join("-");
  const end = dialog.getByLabel("Bitmə tarixi");
  await expect(end).toHaveValue(addMonths(start, 3));
  await expect(dialog.getByText("Müştərinin müddəti: 3 ay")).toBeVisible();

  await dialog.getByRole("button", { name: "6 ay" }).click();
  await expect(end).toHaveValue(addMonths(start, 6));
  await expect(dialog.getByRole("button", { name: "6 ay" })).toHaveAttribute("aria-pressed", "true");

  // Any end date: 45 days after the start.
  const free = new Date(`${start}T00:00:00Z`);
  free.setUTCDate(free.getUTCDate() + 45);
  const freeDay = free.toISOString().slice(0, 10);
  await end.fill(freeDay);
  await expect(dialog.getByText(`${paper(start)} – ${paper(freeDay)}`)).toBeVisible();
  await dialog.getByRole("button", { name: "Yarat" }).click();
  await expect(dialog).toBeHidden();

  // The new document opens; it runs from the start to the chosen end.
  await expect(page).toHaveURL(/\/p\/ETB\?item=\d+/);
  const n = new URL(page.url()).searchParams.get("item") ?? "";
  const alice = await apiAs("alice");
  const doc = (await (await alice.get(`workspaces/${seed.ws}/projects/ETB/items/${n}`)).json()) as { fields: Record<string, unknown> };
  await alice.dispose();
  expect(doc.fields.valid_from).toBe(start);
  expect(doc.fields.valid_until).toBe(freeDay);
});
