(function () {
  "use strict";
  // Which boxes on a page hold a password, for page.js (secretKind). Runs in
  // the Runner's isolated world, from before the page's own scripts, so a
  // box the page shows as a password box and then turns into a text box (a
  // "show password" button) stays a password box for as long as it exists.
  if (window.__remotearcPasswords) return;
  const SENSITIVE_AUTOCOMPLETE =
    "current-password new-password one-time-code cc-name cc-number cc-exp cc-exp-month cc-exp-year cc-csc cc-type".split(
      " ",
    );
  const SENSITIVE_NAME =
    /(passw|passwd|pwd|otp|one[-_ ]?time|verification[-_ ]?code|cvv|cvc|csc|card[-_ ]?num|ccnum|cc[-_]?number|security[-_ ]?code)/i;
  // Words that only look like a password box. Such a box keeps its value out
  // of what the AI reads, and can still be filled: "pass" is also a boarding
  // pass, and a password hint question names the password too.
  const WORDS =
    /(password|passwort|kennwort|contraseña|senha|mot de passe|密码|密碼|口令|パスワード|비밀번호|пароль)/i;
  const PART = /^(pass|pw)$/i;
  const TYPED = /^(|text|email|tel|search|url|number)$/;

  const shown = new WeakSet();
  const isPassword = (el) =>
    !!el && el.tagName === "INPUT" && String(el.type || "").toLowerCase() === "password";
  const note = (el) => isPassword(el) && shown.add(el);
  const sweep = (root) => {
    note(root);
    if (root && root.querySelectorAll) root.querySelectorAll("input").forEach(note);
  };
  new MutationObserver((records) => {
    for (const r of records) {
      if (r.type === "attributes") {
        if (String(r.oldValue || "").toLowerCase() === "password") shown.add(r.target);
        note(r.target);
      } else r.addedNodes.forEach(sweep);
    }
  }).observe(document, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ["type"],
    attributeOldValue: true,
  });
  // Boxes in a shadow root are seen when they are used.
  for (const kind of ["focusin", "input", "keydown", "pointerdown"])
    document.addEventListener(kind, (e) => note(e.composedPath()[0]), true);
  sweep(document);

  window.__remotearcPasswords = {
    /** "password", "likely_password" or "", given the words that label the box. */
    kind(el, label) {
      note(el);
      const type = String(el.type || "").toLowerCase();
      const ac = String(el.getAttribute("autocomplete") || "")
        .toLowerCase()
        .split(/\s+/);
      const hint = [
        el.name,
        el.id,
        el.getAttribute("aria-label"),
        el.getAttribute("placeholder"),
      ].join(" ");
      if (
        type === "password" ||
        shown.has(el) ||
        ac.includes("current-password") ||
        ac.includes("new-password") ||
        SENSITIVE_AUTOCOMPLETE.some((t) => ac.includes(t)) ||
        SENSITIVE_NAME.test(hint)
      )
        return "password";
      const box = el.tagName === "TEXTAREA" || (el.tagName === "INPUT" && TYPED.test(type));
      const parts = [el.name, el.id].flatMap((v) => String(v || "").split(/[-_]/));
      if (box && (parts.some((p) => PART.test(p)) || WORDS.test(hint + " " + label)))
        return "likely_password";
      return "";
    },
  };
})();
