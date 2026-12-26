// Before first paint: the saved theme (components/app/user-menu.tsx), else the
// system's. A file of its own: the Content-Security-Policy refuses inline scripts.
(function () {
  try {
    var t = localStorage.getItem("vaultly.theme");
    var d = t ? t === "dark" : window.matchMedia("(prefers-color-scheme: dark)").matches;
    document.documentElement.classList.toggle("dark", d);
  } catch (e) {}
})();
