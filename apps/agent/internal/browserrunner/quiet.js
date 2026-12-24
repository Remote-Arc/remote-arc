// How long a document has been unchanged and how often it has changed, so the
// Runner can go on as soon as the page has taken in a step instead of after a
// fixed delay. It runs in the Runner's isolated world, on its own because it is
// asked many times during one wait.
(function () {
  // Nodes that change nothing a person can read: trackers, loaders and frames
  // that scripts add in answer to any click.
  const UNREAD = /^(SCRIPT|STYLE|LINK|META|NOSCRIPT|IFRAME|IMG|#comment)$/i;
  const readable = (record) =>
    record.type === "characterData" ||
    [...record.addedNodes, ...record.removedNodes].some((node) => !UNREAD.test(node.nodeName));
  let q = window.__remotearcQuiet;
  if (!q || q.doc !== document) {
    q = window.__remotearcQuiet = {
      doc: document,
      last: performance.now(),
      changes: 0,
      content: 0,
    };
    new MutationObserver((records) => {
      q.last = performance.now();
      q.changes += records.length;
      q.content += records.filter(readable).length;
    }).observe(document, {
      subtree: true,
      childList: true,
      characterData: true,
      attributes: true,
    });
  }
  return {
    idle: Math.round(performance.now() - q.last),
    changes: q.changes,
    content: q.content,
  };
});
