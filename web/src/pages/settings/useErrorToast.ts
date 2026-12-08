import { useToast } from "../../components/toast-context";
import { ta } from "../../i18n-admin";
import { errorText } from "../../lib/errors";

/** Callbacks for admin mutations: success toast, readable error toast. */
export function useFeedback() {
  const toast = useToast();
  return {
    ok: (text: string = ta.saved) => () => {
      toast("success", text);
    },
    fail: (err: unknown) => {
      toast("error", errorText(err));
    },
  };
}
