import type { Item } from "../api/types";
import { useToast } from "../components/toast-context";
import { usePaymentUndo } from "../components/usePaymentUndo";
import { t } from "../i18n";
import { tc } from "../i18n-calendar";
import type { InlineEdit } from "./inline";

/**
 * Saves a yes/no field and offers "Geri qaytar", which writes the previous
 * value back with the next version. A tick of the project's "paid" field is a
 * payment (ADR-0135): its undo is the server's, which also takes back what
 * the payment did. Shared by the table's toggle and the phone's cell sheet.
 */
export function useBooleanSave(item: Item, key: string, label: string, edit: InlineEdit): (value: boolean) => void {
  const toast = useToast();
  const paymentUndo = usePaymentUndo(edit.ws, edit.project);
  const set = (base: Item, value: boolean | null): Promise<Item | undefined> | undefined => {
    const patch = { fields: { [key]: value } };
    const next = { ...base, fields: { ...base.fields, [key]: value } };
    if (edit.commitSaved) return edit.commitSaved(base, patch, next);
    edit.commit(base, patch, next);
    return undefined;
  };
  return (value) => {
    const raw = item.fields[key];
    const prev = typeof raw === "boolean" ? raw : null;
    const saving = set(item, value);
    const toggled = () => {
      toast("success", tc.toggled(label, value ? t.yes : t.no, item.key), {
        label: tc.undo,
        run: () => { void set({ ...item, version: item.version + 1, fields: { ...item.fields, [key]: value } }, prev); },
      });
    };
    if (value && saving) void saving.then((saved) => { if (saved && !paymentUndo(saved)) toggled(); });
    else toggled();
  };
}
