// How long a document has been unchanged and how often it has changed, so the
// Runner can go on as soon as the page has taken in a step instead of after a
// fixed delay. It runs in the Runner's isolated world, on its own because it is
// asked many times during one wait.
//
// Asked with mark, it marks the moment before a step: what was already
// changing then (a ticker, a clock) is left out of "outside", the time since
// anything else changed.
(function (op, a) {
  // Nodes that change nothing a person can read: trackers, loaders and frames
  // that scripts add in answer to any click.
  const UNREAD = /^(SCRIPT|STYLE|LINK|META|NOSCRIPT|IFRAME|IMG|#comment)$/i;
  // What changed in this long before a step counts as already changing.
  const BUSY_BEFORE = 1500;
  // The most elements a part of the page that was already changing may hold.
  const BUSY_MOST = 50;
  // How long changes are remembered, and for how many elements.
  const KEEP = 5000;
  const MOST = 300;
  const readable = (record) =>
    record.type === "characterData" ||
    [...record.addedNodes, ...record.removedNodes].some((node) => !UNREAD.test(node.nodeName));
  const element = (node) => (node && node.nodeType === 1 ? node : node && node.parentElement);
  let q = window.__remotearcQuiet;
  if (!q || q.doc !== document) {
    q = window.__remotearcQuiet = {
      doc: document,
      last: performance.now(),
      changes: 0,
      content: 0,
      // element -> when it last changed
      seen: new Map(),
      busy: [],
      outside: performance.now(),
    };
    const inBusy = (el) => q.busy.some((b) => b === el || (b.contains && b.contains(el)));
    new MutationObserver((records) => {
      const now = performance.now();
      q.last = now;
      q.changes += records.length;
      q.content += records.filter(readable).length;
      for (const record of records) {
        const el = element(record.target);
        if (!el) continue;
        q.seen.delete(el);
        q.seen.set(el, now);
        if (!inBusy(el)) q.outside = now;
      }
      while (q.seen.size > MOST) q.seen.delete(q.seen.keys().next().value);
    }).observe(document, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
    });
  }
  if (a && a.mark) {
    const now = performance.now();
    q.busy = [];
    q.outside = 0;
    for (const [el, at] of q.seen) {
      if (now - at > KEEP) q.seen.delete(el);
      else if (now - at <= BUSY_BEFORE) q.busy.push(el);
    }
    // Only small parts of the page count as already changing (a clock, a
    // counter): a ticker in the page itself, or in a large part of it, would
    // leave out what the step changes. Keep only the outermost.
    q.busy = q.busy.filter(
      (el) =>
        el !== document.documentElement &&
        el !== document.body &&
        el.getElementsByTagName("*").length <= BUSY_MOST,
    );
    q.busy = q.busy.filter((el) => !q.busy.some((b) => b !== el && b.contains(el)));
    for (const [el, at] of q.seen) {
      if (!q.busy.some((b) => b === el || b.contains(el))) q.outside = Math.max(q.outside, at);
    }
  }
  const now = performance.now();
  return {
    idle: Math.round(now - q.last),
    outside: Math.round(now - q.outside),
    changes: q.changes,
    content: q.content,
  };
});
