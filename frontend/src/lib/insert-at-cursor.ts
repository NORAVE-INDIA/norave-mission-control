type Field = HTMLTextAreaElement | HTMLInputElement;

/**
 * Types text into a field where the cursor is (replacing a selection), the way the keyboard would, so the
 * browser's own undo (⌘Z) takes it back. Where the browser cannot, the new value is set through onChange.
 */
export function insertAtCursor(el: Field, text: string, onChange: (value: string) => void) {
  el.focus();
  const from = el.selectionStart ?? el.value.length;
  const to = el.selectionEnd ?? from;
  const typed = typeof document.execCommand === "function" && document.execCommand("insertText", false, text);
  if (!typed) {
    onChange(el.value.slice(0, from) + text + el.value.slice(to));
    const caret = from + text.length;
    requestAnimationFrame(() => el.setSelectionRange(caret, caret));
  }
}
