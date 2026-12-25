/** Saves a file on the reader's computer. */
export function saveFile(content: Blob | string, name: string) {
  const blob =
    typeof content === "string"
      ? new Blob([content], { type: "application/octet-stream" })
      : content;
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  URL.revokeObjectURL(url);
}
