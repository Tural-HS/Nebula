// Saves one period field from a year tab (ADR-0076).
import { useMutation, useQueryClient } from "@tanstack/react-query";

import { api, ApiError, path } from "../api/client";
import { keys, useUpdateItem, type PeriodCell } from "../api/hooks";
import type { FieldValue, Item } from "../api/types";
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

/**
 * Starts a row's next period of one group by hand (ADR-0086): a value typed
 * into an empty cell of the year after the group's newest period. The row
 * then holds the new year's values, the old period keeps its own.
 */
export function useNextPeriod(ws: string, project: string) {
  const qc = useQueryClient();
  const toast = useToast();
  const update = useMutation({
    mutationFn: ({ row, field, value }: { row: Item; field: string; value: FieldValue }) =>
      api<Item>("POST", path`/workspaces/${ws}/projects/${project}/items/${row.number}/next-period`, { version: row.version, field, value }),
    onSuccess: (item) => { qc.setQueryData(keys.item(ws, project, item.number), item); },
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: keys.items(ws, project) });
      void qc.invalidateQueries({ queryKey: ["ws", ws, "p", project, "periods"] });
    },
  });
  return (row: Item, field: string, value: FieldValue) => {
    if (value === null || value === "" || (Array.isArray(value) && value.length === 0)) return;
    update.mutate({ row, field, value }, {
      onError: (e) => { toast("error", e instanceof ApiError && e.isConflict ? t.conflict : e instanceof ApiError ? `${t.errorGeneric}: ${e.message}` : t.errorGeneric); },
    });
  };
}
