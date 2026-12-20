// How RemoteArc Browser presses a key on a shared page (shared_tab_act
// press): the key's events on the focused element, then what a browser does
// by default that a script's key event does not get (Enter submits the form,
// Space presses a button, Tab moves focus, Page Down scrolls). Injected with
// content-script.js, which asks it through globalThis.__remoteArcKeys.
(() => {
  if (globalThis.__remoteArcKeys) return;

  const visible = (element) => {
    const style = getComputedStyle(element);
    const rect = element.getBoundingClientRect();
    return (
      style.visibility !== "hidden" && style.display !== "none" && rect.width > 0 && rect.height > 0
    );
  };

  const KEYS = {
    Enter: { key: "Enter", code: "Enter", keyCode: 13 },
    Tab: { key: "Tab", code: "Tab", keyCode: 9 },
    Escape: { key: "Escape", code: "Escape", keyCode: 27 },
    ArrowDown: { key: "ArrowDown", code: "ArrowDown", keyCode: 40 },
    ArrowUp: { key: "ArrowUp", code: "ArrowUp", keyCode: 38 },
    ArrowLeft: { key: "ArrowLeft", code: "ArrowLeft", keyCode: 37 },
    ArrowRight: { key: "ArrowRight", code: "ArrowRight", keyCode: 39 },
    Space: { key: " ", code: "Space", keyCode: 32 },
    PageDown: { key: "PageDown", code: "PageDown", keyCode: 34 },
    PageUp: { key: "PageUp", code: "PageUp", keyCode: 33 },
    Home: { key: "Home", code: "Home", keyCode: 36 },
    End: { key: "End", code: "End", keyCode: 35 },
    Backspace: { key: "Backspace", code: "Backspace", keyCode: 8 },
  };

  const tabbable = () =>
    Array.from(
      document.querySelectorAll(
        "a[href],button,input,select,textarea,[tabindex]:not([tabindex='-1']),[contenteditable]:not([contenteditable='false'])",
      ),
    ).filter((el) => !el.disabled && (el.type || "").toLowerCase() !== "hidden" && visible(el));

  function dispatchKey(target, name) {
    const k = KEYS[name];
    const init = {
      key: k.key,
      code: k.code,
      keyCode: k.keyCode,
      which: k.keyCode,
      bubbles: true,
      cancelable: true,
      composed: true,
    };
    const proceed = target.dispatchEvent(new KeyboardEvent("keydown", init));
    if (k.key.length === 1 || name === "Enter")
      target.dispatchEvent(new KeyboardEvent("keypress", init));
    target.dispatchEvent(new KeyboardEvent("keyup", init));
    return proceed;
  }

  function press(element, name) {
    if (!KEYS[name]) throw new Error("Unsupported key: " + name);
    const target = element || document.activeElement || document.body;
    if (element) element.focus();
    const proceed = dispatchKey(target, name);
    if (!proceed) return;
    // Default actions a script cannot get from a synthetic key event.
    if (name === "Enter") {
      const form =
        target.form || (typeof target.closest === "function" ? target.closest("form") : null);
      if (form && !(target instanceof HTMLTextAreaElement) && !target.isContentEditable) {
        const submitter = form.querySelector(
          "button[type=submit], input[type=submit], button:not([type])",
        );
        if (typeof form.requestSubmit === "function") form.requestSubmit(submitter || undefined);
        else form.submit();
      } else if (
        target.tagName === "A" ||
        target.tagName === "BUTTON" ||
        target.getAttribute("role") === "button"
      ) {
        target.click();
      }
    } else if (
      name === "Space" &&
      (target.tagName === "BUTTON" ||
        ["checkbox", "radio"].includes(String(target.type || "").toLowerCase()) ||
        target.getAttribute("role") === "button")
    ) {
      target.click();
    } else if (name === "Tab") {
      const list = tabbable();
      const i = list.indexOf(document.activeElement);
      list[(i + 1) % list.length]?.focus();
    } else if (
      ["PageDown", "PageUp", "Home", "End"].includes(name) &&
      !(target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement)
    ) {
      const by = { PageDown: innerHeight * 0.9, PageUp: -innerHeight * 0.9 }[name];
      if (by) scrollBy(0, by);
      else scrollTo(0, name === "Home" ? 0 : document.documentElement.scrollHeight);
    }
  }

  globalThis.__remoteArcKeys = { known: (name) => Boolean(KEYS[name]), press };
})();
