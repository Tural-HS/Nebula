import { useId, useState } from "react";
import { useNavigate } from "react-router";

import { ApiError } from "../api/client";
import { useMe, useMembers, useWorkspaces } from "../api/hooks";
import { useSendMemberRequest } from "../api/memberRequests";
import { tmr } from "../i18n-member-requests";
import { useToast } from "./toast-context";
import { Button, Dialog, FieldError, Input, Label, Select, Textarea } from "./ui";

const MAX_TEXT = 4000;
/** Fields that show their own error under them; any other error shows at the bottom. */
const FIELDS = ["recipient_id", "body", "item_key"];

/**
 * "Yeni tələb yarat" (ADR-0119): pick a workspace (only when there are
 * several), a colleague (members, not guests, not yourself), write the task
 * or question, optionally link an item by its key, and send.
 */
export function NewMemberRequest({ open, onClose }: { open: boolean; onClose: () => void }) {
  return (
    <Dialog open={open} onClose={onClose} title={tmr.dialogTitle} variant="sheet">
      {open && <NewMemberRequestForm onDone={onClose} />}
    </Dialog>
  );
}

function NewMemberRequestForm({ onDone }: { onDone: () => void }) {
  const me = useMe();
  // Guests cannot send (they only read): only workspaces where the user writes.
  const workspaces = (useWorkspaces().data ?? []).filter((w) => w.role !== "guest");
  const [ws, setWs] = useState("");
  const workspace = ws || workspaces[0]?.slug || "";
  const members = useMembers(workspace);
  const recipients = (members.data ?? []).filter((m) => m.role !== "guest" && m.user_id !== me.data?.id);
  const [recipient, setRecipient] = useState("");
  const [body, setBody] = useState("");
  const [itemKey, setItemKey] = useState("");
  const send = useSendMemberRequest();
  const toast = useToast();
  const navigate = useNavigate();
  const id = useId();

  const submit = () => {
    const key = itemKey.trim();
    send.mutate(
      { workspace, recipient_id: recipient, body, ...(key ? { item_key: key } : {}) },
      {
        onSuccess: () => {
          toast("success", tmr.sent);
          onDone();
          void navigate("/requests?tab=sent");
        },
      },
    );
  };

  const ready = workspace !== "" && recipient !== "" && body.trim() !== "" && !send.isPending;
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
      className="space-y-4"
    >
      {workspaces.length > 1 && (
        <div>
          <Label htmlFor={`${id}-ws`}>{tmr.workspace}</Label>
          <Select
            id={`${id}-ws`}
            value={workspace}
            onChange={(e) => {
              setWs(e.target.value);
              setRecipient("");
            }}
          >
            {workspaces.map((w) => (
              <option key={w.slug} value={w.slug}>{w.name}</option>
            ))}
          </Select>
        </div>
      )}
      <div>
        <Label htmlFor={`${id}-to`}>{tmr.recipient}</Label>
        <Select id={`${id}-to`} required value={recipient} onChange={(e) => { setRecipient(e.target.value); }}>
          <option value="" disabled>{tmr.recipientPick}</option>
          {recipients.map((m) => (
            <option key={m.user_id} value={m.user_id}>{m.display_name}</option>
          ))}
        </Select>
        {members.isSuccess && recipients.length === 0 && <p className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{tmr.noMembers}</p>}
        <FieldError error={send.error} field="recipient_id" />
      </div>
      <div>
        <Label htmlFor={`${id}-body`}>{tmr.body}</Label>
        <Textarea
          id={`${id}-body`}
          required
          rows={5}
          maxLength={MAX_TEXT}
          placeholder={tmr.bodyHint}
          value={body}
          onChange={(e) => { setBody(e.target.value); }}
        />
        <FieldError error={send.error} field="body" />
      </div>
      <div>
        <Label htmlFor={`${id}-item`}>{tmr.itemKey}</Label>
        <Input
          id={`${id}-item`}
          placeholder={tmr.itemKeyHint}
          autoComplete="off"
          value={itemKey}
          onChange={(e) => { setItemKey(e.target.value); }}
        />
        <FieldError error={send.error} field="item_key" />
      </div>
      {send.error != null && !FIELDS.includes(send.error instanceof ApiError ? (send.error.field ?? "") : "") && <FieldError error={send.error} />}
      <p className="text-xs text-zinc-500 dark:text-zinc-400">{tmr.soundHint}</p>
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onDone}>{tmr.cancel}</Button>
        <Button type="submit" variant="primary" disabled={!ready}>{tmr.send}</Button>
      </div>
    </form>
  );
}
