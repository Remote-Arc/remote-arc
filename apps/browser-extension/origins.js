// Web addresses the way Chrome's host permissions see them.

export const originOf = (url) => {
  try {
    const u = new URL(url);
    return u.protocol === "http:" || u.protocol === "https:" ? u.origin : "";
  } catch {
    return "";
  }
};

// Chrome's host permissions name a scheme and host (any port), so sites are
// kept the same way.
export const siteKey = (origin) => {
  try {
    const u = new URL(origin);
    return u.protocol === "http:" || u.protocol === "https:" ? u.protocol + "//" + u.hostname : "";
  } catch {
    return "";
  }
};
export const patternOf = (origin) => siteKey(origin) + "/*";
