// File fields on a shared page, for shared_tab_act upload. A snapshot lists
// every file field, also one the page hides behind its own "Upload" button,
// with what it accepts. An upload puts the one file the worker read
// (file-uploads.js) into the field as a pick in the file dialog would, with
// the events a site listens for. The page bar outlines where it went.
// Injected with content-script.js, which asks it through
// globalThis.__remoteArcFiles.
(() => {
  if (globalThis.__remoteArcFiles) return;

  const words = (value, max) =>
    String(value ?? "")
      .replace(/\s+/g, " ")
      .trim()
      .slice(0, max);

  const isFile = (element) =>
    element instanceof HTMLInputElement && (element.type || "").toLowerCase() === "file";

  const shown = (element) => {
    const style = getComputedStyle(element);
    const rect = element.getBoundingClientRect();
    return (
      style.visibility !== "hidden" && style.display !== "none" && rect.width > 0 && rect.height > 0
    );
  };

  // A hidden field is known by the box it sits in: its label, or the words
  // of the nearest box that shows any ("Resume · Drop a file or browse").
  function place(element) {
    let box = element.parentElement;
    for (let depth = 0; box && depth < 4; depth += 1, box = box.parentElement) {
      if (box === document.body) break;
      const text = words(box.innerText, 120);
      if (text) return { box, text };
    }
    return { box: null, text: "" };
  }

  // What helps pick the field and the file. label is the page's own label
  // when it has one (content-script.js), else the words around the field.
  function describe(element, label) {
    const accept = words(element.getAttribute("accept"), 200);
    const near = label ? "" : place(element).text;
    return {
      canUpload: !element.disabled,
      ...(accept ? { accept } : {}),
      ...(element.multiple ? { multiple: true } : {}),
      ...(near ? { label: near } : {}),
    };
  }

  // accept lists extensions (.pdf), types (application/pdf) or families (image/*).
  function accepts(element, name, type) {
    const rules = String(element.getAttribute("accept") || "")
      .split(",")
      .map((rule) => rule.trim().toLowerCase())
      .filter(Boolean);
    if (!rules.length) return true;
    const lower = name.toLowerCase();
    return rules.some((rule) =>
      rule.startsWith(".")
        ? lower.endsWith(rule)
        : rule.endsWith("/*")
          ? type.startsWith(rule.slice(0, -1))
          : type === rule,
    );
  }

  function bytesOf(data) {
    const binary = atob(String(data || ""));
    const bytes = new Uint8Array(binary.length);
    for (let at = 0; at < binary.length; at += 1) bytes[at] = binary.charCodeAt(at);
    return bytes;
  }

  // The field takes this file: checked before the owner is asked or the file
  // is read, and again as it goes in.
  function check(element, file) {
    if (!isFile(element))
      throw new Error(
        "UPLOAD_NOT_A_FILE_FIELD: this ref is not a file field. Read the page again and pass the ref of one with canUpload.",
      );
    const name = words(file?.name, 255);
    const type = words(file?.type, 120);
    if (!accepts(element, name, type))
      throw new Error(
        "UPLOAD_NOT_ACCEPTED: this field takes " +
          words(element.getAttribute("accept"), 200) +
          ". Nothing was uploaded.",
      );
    return { ok: true, action: "upload", name, type };
  }

  // Puts the file in the field, in place of any file it held, and tells the
  // page. The bar's outline goes on the field, or the box a hidden one is in.
  function put(element, file) {
    const { name, type } = check(element, file);
    const bytes = bytesOf(file?.data);
    const list = new DataTransfer();
    list.items.add(new File([bytes], name, { type, lastModified: Date.now() }));
    element.files = list.files;
    element.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
    element.dispatchEvent(new Event("change", { bubbles: true }));
    globalThis.__remoteArcUploaded = shown(element) ? element : place(element).box;
    return { ok: true, action: "upload", uploaded: { name, size: bytes.length } };
  }

  // The worker sends the file's bytes only after the owner allowed it; before
  // that, it sends the name and type to check the field.
  const upload = (element, file) =>
    file?.data === undefined ? check(element, file) : put(element, file);

  globalThis.__remoteArcFiles = { isFile, describe, upload };
})();
