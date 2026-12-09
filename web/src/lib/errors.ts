// One text for any failed action (UI audit): the API client already turned
// the server's code into a sentence that says what happened and what to do
// (api/client.ts describeError), so screens show that instead of a generic
// "it failed" that hides the reason.
import { ApiError } from "../api/client";
import { t } from "../i18n";

export function errorText(err: unknown): string {
  return err instanceof ApiError && err.message ? err.message : t.errorGeneric;
}
