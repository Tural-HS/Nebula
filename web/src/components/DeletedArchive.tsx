// The deleted archive of a non-strict project (ADR-0132): soft-deleted items,
// read-only, with who deleted them and when; admins restore them one by one.
// Strict projects keep their own archive, the cancelled list (ADR-0121).
import { useDeletedItems, useRestoreItem, type DeletedItem } from "../api/deleted";
import { t } from "../i18n";
import { errorText } from "../lib/errors";
import { formatDateTime } from "../lib/format";
import { useConfirm } from "./confirm-context";
import { useToast } from "./toast-context";
import { Button, EmptyState, ErrorState, Spinner, StatusBadge } from "./ui";

export function DeletedArchive({ ws, project }: { ws: string; project: string }) {
  const list = useDeletedItems(ws, project, true);
  const restore = useRestoreItem(ws, project);
  const confirm = useConfirm();
  const toast = useToast();
  const tt = t.trash;

  const onRestore = async (it: DeletedItem) => {
    if (!(await confirm({ title: tt.restoreTitle(it.key), body: tt.restoreBody, action: tt.restore }))) return;
    restore.mutate(it.number, {
      onSuccess: () => { toast("success", tt.restored(it.key)); },
      onError: (err) => { toast("error", errorText(err)); },
    });
  };

  if (list.isPending) return <Spinner />;
  if (list.isError) return <ErrorState error={list.error} onRetry={() => void list.refetch()} />;
  const rows = list.data.pages.flatMap((p) => p.items);

  return (
    <section aria-label={t.deletedArchive} className="flex min-h-0 flex-1 flex-col overflow-auto" data-testid="deleted-archive">
      <p className="border-b border-zinc-200 bg-zinc-50 px-4 py-2 text-xs text-zinc-600 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-300">
        {tt.hint}
      </p>
      {rows.length === 0 ? (
        <EmptyState>{tt.empty}</EmptyState>
      ) : (
        <table className="w-full text-sm">
          <thead className="sticky top-0 bg-white text-left text-xs text-zinc-500 dark:bg-zinc-900 dark:text-zinc-400">
            <tr>
              <th scope="col" className="px-4 py-2 font-medium">{tt.item}</th>
              <th scope="col" className="px-2 py-2 font-medium max-md:hidden">{tt.type}</th>
              <th scope="col" className="px-2 py-2 font-medium max-md:hidden">{tt.status}</th>
              <th scope="col" className="px-2 py-2 font-medium">{tt.deletedBy}</th>
              <th scope="col" className="px-2 py-2 font-medium">{tt.deletedAt}</th>
              <th scope="col" className="px-4 py-2"><span className="sr-only">{tt.restore}</span></th>
            </tr>
          </thead>
          <tbody>
            {rows.map((it) => (
              <tr key={it.number} className="border-t border-zinc-100 dark:border-zinc-800" data-testid="deleted-row">
                <td className="px-4 py-2">
                  <span className="mr-2 font-mono text-xs text-zinc-500 tabular-nums">{it.key}</span>
                  <span className="text-zinc-900 dark:text-zinc-100">{it.title}</span>
                </td>
                <td className="px-2 py-2 text-zinc-600 max-md:hidden dark:text-zinc-300">{it.type.name}</td>
                <td className="px-2 py-2 max-md:hidden"><StatusBadge name={it.status.name} category={it.status.category} /></td>
                <td className="px-2 py-2 text-zinc-700 dark:text-zinc-300">{it.deleted_by ?? tt.unknown}</td>
                <td className="px-2 py-2 whitespace-nowrap text-zinc-600 tabular-nums dark:text-zinc-300">{formatDateTime(it.deleted_at)}</td>
                <td className="px-4 py-2 text-right">
                  <Button
                    disabled={restore.isPending}
                    aria-label={`${tt.restore} ${it.key}`}
                    onClick={() => void onRestore(it)}
                  >
                    {tt.restore}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {list.hasNextPage && (
        <div className="p-4 text-center">
          <Button disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>{tt.more}</Button>
        </div>
      )}
    </section>
  );
}
