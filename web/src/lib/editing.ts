// The browser's rich-text commands for a contenteditable (ADR-0115). They are
// marked deprecated, but every browser implements them and the platform has
// no replacement; the letter editor needs only these few. Kept here so the
// rest of the code does not touch them.
/* eslint-disable @typescript-eslint/no-deprecated -- see above */

export type EditCommand = "bold" | "italic" | "insertOrderedList" | "insertUnorderedList";

/** Runs an editing command on the selection, writing <b>/<i> and <p>. */
export function runCommand(name: EditCommand): void {
  exec("styleWithCSS", "false");
  exec("defaultParagraphSeparator", "p");
  exec(name);
}

/** New paragraphs are <p>, as the letter's text has them. */
export function paragraphsAsP(): void {
  exec("defaultParagraphSeparator", "p");
}

/** Inserts plain text at the caret, as typing would (undo works). */
export function insertText(text: string): void {
  exec("insertText", text);
}

/** A command the browser does not know does nothing. */
function exec(name: string, value?: string): void {
  try {
    document.execCommand(name, false, value);
  } catch {
    // Not supported here (jsdom, an old browser): typing still works.
  }
}

/** Whether the selection has the command's formatting. */
export function commandActive(name: EditCommand): boolean {
  try {
    return document.queryCommandState(name);
  } catch {
    return false;
  }
}
