import dates from "./doc-dates.generated.json" with { type: "json" };

/** The day a guide's text last changed, as people write it, or undefined where it is not known. */
export function docUpdated(slug: string, language: "en" | "zh") {
  const day = (dates as Record<string, string>)[slug];
  return (
    day &&
    new Date(day + "T12:00:00Z").toLocaleDateString(language === "zh" ? "zh-CN" : "en-US", {
      year: "numeric",
      month: "long",
      day: "numeric",
      timeZone: "UTC",
    })
  );
}
