import type { FieldDefinition } from "../api/types";
import { cellHref } from "../lib/inline";
import { isPhoneField, telHref } from "../lib/phone";

/**
 * The item panel's values on a phone (ADR-0155): name left, value right, a
 * line under each. The editors stay real inputs; only their frame is hidden
 * until they are used, so the list reads as data.
 */
export const phoneRows =
  "grid grid-cols-[minmax(6rem,38%)_minmax(0,1fr)] [&>*]:flex [&>*]:min-h-12 [&>*]:min-w-0 [&>*]:items-center [&>*]:border-b [&>*]:border-zinc-200 dark:[&>*]:border-zinc-800 " +
  "[&>:nth-child(odd)]:pr-3 [&>:nth-child(even)]:justify-end [&>:nth-child(even)]:text-right [&>:nth-child(even)>div]:min-w-0 [&>:nth-child(even)>div]:flex-1 " +
  "[&_input:not([type=checkbox]):not(:focus)]:ring-transparent [&_select:not(:focus)]:ring-transparent [&_input]:min-w-0 [&_input]:bg-transparent [&_select]:bg-transparent [&_input]:pr-0 [&_input]:text-right [&_select]:[text-align-last:right] " +
  "[&_input:is([type=date],[type=datetime-local])]:ml-auto [&_input:is([type=date],[type=datetime-local])]:block [&_input:is([type=date],[type=datetime-local])]:w-auto " +
  "[&_input[type=checkbox]]:my-3 [&_input[type=checkbox]]:mr-0 [&_input[type=checkbox]]:size-5";

/** What a phone, e-mail or address field opens, or null. */
export function inlineLink(def: FieldDefinition, v: unknown): { href: string; call: boolean } | null {
  const tel = isPhoneField(def) ? telHref(v) : null;
  const href = tel ?? cellHref(def, v);
  return href ? { href, call: tel !== null } : null;
}
