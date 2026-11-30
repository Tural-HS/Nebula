// Saves one period field from a year tab (ADR-0076).
import { useQueryClient } from "@tanstack/react-query";

import { ApiError } from "../api/client";
import { useUpdateItem, type PeriodCell } from "../api/hooks";
import type { FieldValue } from "../api/types";
import { t } from "../i18n";
import { useToast } from "./toast-context";

/** Saves one period field, reporting conflicts, then refreshes the period table. */
export function usePeriodSave(ws: string, project: string, periodProjectKey: string) {
  const qc = useQueryClient();
  const toast = useToast();
  const update = useUpdateItem(ws, periodProjectKey);
  return (c: PeriodCell, key: string, v: FieldValue) => {
    if (JSON.stringify(c.fields[key] ?? null) === JSON.stringify(v ?? null)) return;
    update.mutate({ n: c.number, patch: { version: c.version, fields: { [key]: v } } }, {
      onError: (e) => { toast("error", e instanceof ApiError && e.isConflict ? t.conflict : t.errorGeneric); },
      onSettled: () => { void qc.invalidateQueries({ queryKey: ["ws", ws, "p", project, "periods"] }); },
    });
  };
}
