import type { APIResponse } from "@playwright/test";

import { apiAs, authFile, expect, openNewItemForm, seedWorkspace, test, zip, type Seed } from "./fixtures";

// A lease's drivers (ADR-0099): added on the lease's card, the automation
// issues the driver's power of attorney, the row shows it; drivers stay off
// the project's lists (card-only type); "remove" cancels a driver.
// Synthetic people and numbers only.

test.use({ storageState: authFile("alice") });

let seed: Seed;

const template = zip({
  "[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
  "word/document.xml": `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="w"><w:body>` +
    `<w:p><w:r><w:t>№ {{doc_number}}: {{title | upper}} / {{field.dl_number}}</w:t></w:r></w:p>` +
    `<w:p><w:r><w:t>{{field.valid_from}} – {{field.valid_until}}</w:t></w:r></w:p></w:body></w:document>`,
});

test.beforeAll(async () => {
  seed = await seedWorkspace("member");
  const alice = await apiAs("alice");
  const ws = `workspaces/${seed.ws}`;
  const ok = async (p: Promise<APIResponse>, want: number) => {
    const r = await p;
    expect(r.status(), await r.text()).toBe(want);
    return r;
  };
  for (const [key, type] of [["phone", "text"], ["dl_number", "text"], ["valid_from", "date"], ["valid_until", "date"]]) {
    await ok(alice.post(`${ws}/fields`, { data: { key, name: key, type } }), 201);
  }
  const types = (await (await alice.get(`${ws}/item-types`)).json()) as { item_types: { key: string; workflow_id: string }[] };
  const wf = types.item_types.find((x) => x.key === "task")?.workflow_id;
  await ok(alice.post(`${ws}/item-types`, { data: { key: "driver", name: "Sürücü", workflow_id: wf } }), 201);
  await ok(alice.post(`${ws}/item-types`, { data: { key: "poa", name: "Etibarnamə", workflow_id: wf } }), 201);
  await ok(alice.patch(`${ws}/item-types/driver`, { data: { card_only: true } }), 200);
  for (const [type, keys] of [["task", ["phone"]], ["driver", ["phone", "dl_number"]], ["poa", ["phone", "dl_number", "valid_from", "valid_until"]]] as const) {
    for (const k of keys) await ok(alice.put(`${ws}/item-types/${type}/fields/${k}`, { data: { required: false } }), 200);
  }
  await ok(alice.post(`${ws}/projects`, { data: { key: "ETB", name: "Etibarnamələr" } }), 201);
  const config = { name: "Etibarnamə", project: "ETB", source_project: seed.project, type_key: "poa", copy_fields: ["phone"],
    holder_type_key: "driver", holder_fields: ["phone", "dl_number"], start_field: "valid_from", end_field: "valid_until", valid_months: 1, number_prefix: "ETL-" };
  const tpl = (await (await ok(alice.post(`${ws}/document-templates`, {
    multipart: { config: JSON.stringify(config), file: { name: "poa.docx", mimeType: "application/octet-stream", buffer: template } },
  }), 201)).json()) as { id: string };
  await ok(alice.post(`${ws}/automations`, { data: { name: "Sürücü → etibarnamə", trigger: "item.created",
    conditions: [{ field: "type", op: "eq", value: "driver" }],
    actions: [{ type: "issue_document", template_id: tpl.id, holders: "trigger" }] } }), 201);
  await ok(alice.post(`${ws}/projects/${seed.project}/items`, { data: { title: "Müştəri Bir", fields: { phone: "0501234567" } } }), 201);
  await alice.dispose();
});

test("a driver added on the lease card gets a power of attorney; drivers stay off the list", async ({ page }) => {
  await page.goto(seed.url + "?item=1");
  const block = page.getByTestId("drivers-block");
  await expect(block.getByText("Müştəri Bir")).toBeVisible();

  await block.getByRole("button", { name: "+ Sürücü əlavə et" }).click();
  const dialog = page.getByRole("dialog", { name: "+ Sürücü əlavə et" });
  await expect(dialog.getByLabel("Tip")).toHaveCount(0); // only the driver's fields
  // Only what the document prints: the phone is copied but not printed (ADR-0101).
  await expect(dialog.getByLabel("phone")).toHaveCount(0);
  await dialog.getByLabel("Ad, soyad, ata adı").fill("Quliyev Orxan Kamal oğlu");
  await dialog.getByLabel("dl_number").fill("XX000003");
  await dialog.getByRole("button", { name: "Yarat" }).click();

  const row = block.getByRole("listitem").filter({ hasText: "Quliyev Orxan Kamal oğlu" });
  await expect(row.getByRole("link", { name: /^ETB-\d+$/ })).toBeVisible({ timeout: 20_000 });
  await expect(row.getByText(/tarixinədək$/)).toBeVisible();
  await expect(row.getByText(/^№ ETL-\d+$/)).toBeVisible();

  // Not on the project's list, nor in its count.
  await page.goto(seed.url);
  await expect(page.getByText("Müştəri Bir").first()).toBeVisible();
  await expect(page.getByText("Quliyev Orxan Kamal oğlu")).toHaveCount(0);

  // Remove: asks first, then the driver shows as cancelled with no action.
  await page.goto(seed.url + "?item=1");
  await row.getByRole("button", { name: "Çıxar" }).click();
  await page.getByRole("dialog", { name: "Quliyev Orxan Kamal oğlu sürücülərdən çıxarılsın?" }).getByRole("button", { name: "Çıxar" }).click();
  await expect(row.getByRole("button", { name: "Çıxar" })).toHaveCount(0);
});

test("a new lease asks for additional drivers and adds them under it", async ({ page }) => {
  await page.goto(seed.url);
  await expect(page.getByText("Müştəri Bir").first()).toBeVisible();
  // New items open the full form: drivers must be asked about.
  await openNewItemForm(page);
  const dialog = page.getByRole("dialog", { name: "Yeni tapşırıq" });
  await dialog.getByLabel("Başlıq").fill("Müştəri İki");
  await expect(dialog.getByText("Əlavə sürücü olacaq?")).toBeVisible();
  await dialog.getByRole("button", { name: "Yarat" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Seçin: əlavə sürücü olacaq, ya yox");

  await dialog.getByLabel("Bəli").check();
  await dialog.getByLabel("Ad, soyad, ata adı").fill("Həsənova Leyla Rauf qızı");
  await expect(dialog.getByLabel("phone")).toHaveCount(0);
  await dialog.getByLabel("dl_number").fill("XX000003");
  await dialog.getByRole("button", { name: "Yarat" }).click();
  await expect(dialog).toBeHidden();

  // The new lease opens; its drivers block lists the driver with the document.
  const block = page.getByTestId("drivers-block");
  const row = block.getByRole("listitem").filter({ hasText: "Həsənova Leyla Rauf qızı" });
  await expect(row.getByRole("link", { name: /^ETB-\d+$/ })).toBeVisible({ timeout: 20_000 });
});
