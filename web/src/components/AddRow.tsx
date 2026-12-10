// The "+ New …" row at the end of a table: type a title, Enter creates the
// item in place and keeps the row open for the next one, Escape closes it.
// Like adding a line to a spreadsheet; the other cells are filled in the
// table afterwards.
import { useId, useState, type KeyboardEvent } from "react";

import { t } from "../i18n";
import { cn } from "../lib/cn";

export function AddRow({ label, busy, onCreate, onFull, full = false, needsFull }: {
  label: string;
  busy: boolean;
  /** Creates the item; resolves when it is saved, rejects on failure. */
  onCreate: (title: string) => Promise<unknown>;
  /** Opens the full form (type, assignee, due date, required fields). */
  onFull: () => void;
  /** The type needs more than a title: the row opens the full form. */
  full?: boolean;
  /** Asked on click when full is false: whether the row should open the full form after all. */
  needsFull?: () => Promise<boolean>;
}) {
  const id = useId();
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState("");
  const submit = () => {
    const v = title.trim();
    if (!v || busy) return;
    onCreate(v).then(() => { setTitle(""); }, () => { /* the caller shows the error; keep the text */ });
  };
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter") {
      e.preventDefault();
      submit();
    } else if (e.key === "Escape") {
      e.preventDefault();
      setTitle("");
      setOpen(false);
    }
  };
  const row = "sticky left-0 flex h-10 w-full max-w-[min(100%,48rem)] items-center gap-2 px-3 text-sm";
  if (!open) {
    return (
      <button type="button" data-add-row="" onClick={() => {
        if (full) { onFull(); return; }
        if (!needsFull) { setOpen(true); return; }
        needsFull().then((yes) => { if (yes) onFull(); else setOpen(true); }, () => { setOpen(true); });
      }}
        className={cn(row, "text-brand-700 hover:bg-zinc-50 focus-visible:bg-zinc-50 dark:text-brand-300 dark:hover:bg-zinc-800/60 dark:focus-visible:bg-zinc-800/60")}>
        <span aria-hidden className="text-base leading-none">+</span>
        {label}
      </button>
    );
  }
  return (
    <div className={row}>
      <label htmlFor={id} className="sr-only">{label}</label>
      <span aria-hidden className="text-base leading-none text-brand-700 dark:text-brand-300">+</span>
      <input id={id} autoFocus value={title} maxLength={500} readOnly={busy} aria-busy={busy} placeholder={label} aria-describedby={`${id}-hint`}
        onChange={(e) => { setTitle(e.target.value); }} onKeyDown={onKey}
        onBlur={() => { if (!title.trim()) setOpen(false); }}
        className="h-8 min-w-0 flex-1 rounded-md bg-white px-2 ring-1 ring-brand-500 outline-none dark:bg-zinc-900" />
      <span id={`${id}-hint`} className="shrink-0 text-xs text-zinc-500 max-lg:hidden dark:text-zinc-400">{t.addRowHint}</span>
      <button type="button" className="shrink-0 rounded px-1.5 py-1 text-xs text-brand-700 hover:underline dark:text-brand-300"
        onMouseDown={(e) => { e.preventDefault(); /* keep the input's text */ }} onClick={() => { setOpen(false); onFull(); }}>
        {t.fullForm}
      </button>
    </div>
  );
}
