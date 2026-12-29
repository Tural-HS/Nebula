// "New outgoing letter" (ADR-0111): in a register project with a letterhead,
// creates an empty letter with the next register number and opens it.
import { useState, type ReactNode, type SyntheticEvent } from "react";

import { useCreateLetter, useLetterBlanks, type LetterBlank } from "../api/documents";
import type { Item } from "../api/types";
import { tdoc } from "../i18n-documents";
import { Button, Dialog, FieldError, Input, Label } from "./ui";
import { useToast } from "./toast-context";

export function NewLetterButton({ ws, project, onCreated, wrap = (buttons) => buttons }: {
  ws: string; project: string; onCreated: (item: Item) => void;
  /** Puts the buttons in a menu (phones); the dialog stays outside it, so
   * closing the menu does not close the form. */
  wrap?: (buttons: ReactNode) => ReactNode;
}) {
  const blanks = useLetterBlanks(ws, project);
  const [blank, setBlank] = useState<LetterBlank | null>(null);
  const list = blanks.data?.blanks ?? [];
  if (list.length === 0) return null;
  return (
    <>
      {wrap(list.map((b) => (
        <Button key={b.template_id} onClick={() => { setBlank(b); }}>
          {list.length > 1 ? tdoc.newLetterFrom(b.name) : tdoc.newLetter}
        </Button>
      )))}
      <Dialog open={blank !== null} onClose={() => { setBlank(null); }} title={tdoc.newLetter}>
        {blank && <NewLetterForm ws={ws} project={project} blank={blank} onDone={(it) => { setBlank(null); onCreated(it); }} />}
      </Dialog>
    </>
  );
}

function NewLetterForm({ ws, project, blank, onDone }: { ws: string; project: string; blank: LetterBlank; onDone: (item: Item) => void }) {
  const create = useCreateLetter(ws, project);
  const toast = useToast();
  const [title, setTitle] = useState("");
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    create.mutate({ template_id: blank.template_id, title: title.trim() }, {
      onSuccess: (it) => {
        const no = it.fields[blank.number_field];
        toast("success", tdoc.letterCreated(it.key, typeof no === "number" ? String(no) : ""));
        onDone(it);
      },
    });
  };
  return (
    <form onSubmit={submit} className="space-y-4">
      <div>
        <Label htmlFor="letter-title">{tdoc.letterTitle}</Label>
        <Input id="letter-title" value={title} onChange={(e) => { setTitle(e.target.value); }} required maxLength={500} autoFocus
          aria-describedby="letter-title-hint" />
        <p id="letter-title-hint" className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{tdoc.letterTitleHint}</p>
      </div>
      <FieldError error={create.error} />
      <div className="flex justify-end">
        <Button type="submit" variant="primary" disabled={create.isPending || title.trim() === ""}>{tdoc.letterCreate}</Button>
      </div>
    </form>
  );
}
