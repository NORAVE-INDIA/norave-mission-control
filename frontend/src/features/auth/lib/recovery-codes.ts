/** The text file people keep their recovery codes in. */
export function recoveryCodesText(codes: readonly string[], email: string): string {
  return [
    "NORAVÉ Mission Control recovery codes",
    `For ${email}`,
    "",
    "Each code works once. Keep this file somewhere safe and private.",
    "",
    ...codes,
    "",
  ].join("\n");
}

/** Saves text as a file through the browser's download. */
export function downloadText(filename: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "text/plain;charset=utf-8" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
