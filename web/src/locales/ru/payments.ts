// Russian strings for undoing a payment (ADR-0135).
import type { Messages } from "../../i18n/locale";

export const tpm: Messages["payments"] = {
  recorded: (key: string) => `${key}: оплата отмечена`,
  undo: "Отменить",
  undone: (key: string) => `${key}: оплата отменена`,
  undoneDetails: (restored: string[], documents: string[]) =>
    [restored.length > 0 ? `восстановлено: ${restored.join(", ")}` : "", documents.length > 0 ? `аннулировано: ${documents.join(", ")}` : ""].filter(Boolean).join("; "),
  skipped: (keys: string[]) => `оставлено как есть: ${keys.join(", ")}`,
  failed: "Не удалось отменить оплату",
  revertLast: "Отменить последнюю оплату",
  revertTitle: (key: string) => `${key}: отменить последнюю оплату`,
  revertBody: (due: string | null, paidOn: string) =>
    `${due ? `Оплата за ${due}` : "Оплата"} (отмечена ${paidOn}) и всё, что она сделала, будут отменены: «Оплачено», статус, остаток, запись о просрочке, переход на следующий месяц, удаление из списка рисков и выданные доверенности (их номера освобождаются). Возможно только в день оплаты.`,
  confirm: "Отменить",
  act: {
    reverted: "отменил(а) оплату",
    corrected: "исправил(а) историю просрочек",
  },
};
