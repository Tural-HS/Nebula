// The issue dialog of a template with a validity period (ADR-0134): the
// start the server dates the document from, buttons for 1 / 3 / 6 / 12
// months that set the end date, and a date picker for any other end.
import { useId, useState, type SyntheticEvent } from "react";

import type { IssuableTemplate } from "../api/documents";
import { tdoc } from "../i18n-documents";
import { addMonths, ISSUE_MONTHS, nextDay, paperDate } from "../lib/documents";
import { Button, Dialog, FieldError, Input, Label } from "./ui";

export function IssueDialog({ template, open, pending, error, onClose, onIssue }: {
  template: IssuableTemplate; open: boolean; pending: boolean; error: unknown;
  onClose: () => void; onIssue: (end: string) => void;
}) {
  return (
    <Dialog open={open} onClose={onClose} title={tdoc.issueTitle(template.name)}>
      {open && template.start && (
        <IssueForm start={template.start} months={template.months ?? 1} pending={pending} error={error}
          onCancel={onClose} onIssue={onIssue} />
      )}
    </Dialog>
  );
}

function IssueForm({ start, months, pending, error, onCancel, onIssue }: {
  start: string; months: number; pending: boolean; error: unknown; onCancel: () => void; onIssue: (end: string) => void;
}) {
  const [end, setEnd] = useState(() => addMonths(start, months));
  const endId = useId();
  const hintId = useId();
  const valid = /^\d{4}-\d{2}-\d{2}$/.test(end) && end > start;
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    if (valid) onIssue(end);
  };
  return (
    <form onSubmit={submit} className="space-y-4">
      <div>
        <span className="text-sm font-medium">{tdoc.issueStart}</span>
        <p className="mt-1 text-sm" data-testid="issue-start">{paperDate(start)}</p>
      </div>
      <fieldset>
        <legend className="text-sm font-medium">{tdoc.issueDuration}</legend>
        <div className="mt-1 flex flex-wrap gap-2">
          {ISSUE_MONTHS.map((n) => {
            const day = addMonths(start, n);
            return (
              <Button key={n} type="button" aria-pressed={end === day} variant={end === day ? "primary" : "secondary"}
                onClick={() => { setEnd(day); }}>
                {tdoc.issueMonths(n)}
              </Button>
            );
          })}
        </div>
        <p className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{tdoc.issueCustomerDefault(months)}</p>
      </fieldset>
      <div>
        <Label htmlFor={endId}>{tdoc.issueEnd}</Label>
        <Input id={endId} type="date" value={end} min={nextDay(start)}
          onChange={(e) => { setEnd(e.target.value); }} required aria-describedby={hintId} aria-invalid={!valid} />
        <p id={hintId} className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">
          {valid ? tdoc.period(paperDate(start), paperDate(end)) : tdoc.issueEndAfterStart}
        </p>
      </div>
      <FieldError error={error} />
      <div className="flex justify-end gap-2">
        <Button type="button" onClick={onCancel}>{tdoc.issueCancel}</Button>
        <Button type="submit" variant="primary" disabled={pending || !valid}>{tdoc.issueSubmit}</Button>
      </div>
    </form>
  );
}
