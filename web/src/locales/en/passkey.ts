// English strings for Face ID / fingerprint sign-in (ADR-0152).
import type { Messages } from "../../i18n/locale";

export const tpk: Messages["passkey"] = {
  add: "Face ID / fingerprint sign-in",
  hint: "Add this device: next time you will not need the password and code.",
  added: "This device was added. Next time sign in with Face ID or fingerprint.",
  failed: "The device could not be added. Try again.",
};
