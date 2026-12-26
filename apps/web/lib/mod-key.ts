/** The key that goes with a letter in a shortcut, on this computer. */
export const modKey = () =>
  typeof navigator === "undefined" || /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl";
