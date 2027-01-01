import type { DocTopic } from "./catalog.js";

/** The AIs with an install page of their own, /install/<slug>, in the order the site names them. */
export const AI_CLIENT_SLUGS = ["chatgpt", "claude", "cursor", "gemini", "antigravity"] as const;
export type AiClientSlug = (typeof AI_CLIENT_SLUGS)[number];
/** What has an install page whose steps are a guide too: an AI, or Claude Code's cloud sessions. */
export type InstallGuide = AiClientSlug | "claude-cloud";

/** Its name, and the one its page is headed with where that says more. */
const NAMES: Record<AiClientSlug, { name: string; full?: { en: string; zh: string } }> = {
  chatgpt: { name: "ChatGPT" },
  claude: { name: "Claude" },
  cursor: {
    name: "Grok Build",
    full: { en: "Grok Build (formerly Cursor)", zh: "Grok Build（原 Cursor）" },
  },
  gemini: { name: "Gemini" },
  antigravity: { name: "Antigravity" },
};

const aiGuides: DocTopic[] = AI_CLIENT_SLUGS.map((slug) => {
  const { name, full = { en: name, zh: name } } = NAMES[slug];
  return {
    slug,
    client: slug,
    group: "start",
    title: { en: `Set up RemoteArc in ${full.en}`, zh: `在 ${full.zh} 里使用 RemoteArc` },
    description: {
      en: `Three steps, and ${name} can read files and run commands on your own computer.`,
      zh: `三步之后，${name} 就能在你自己的电脑上读文件、运行命令。`,
    },
  };
});

/**
 * /docs/<slug>: how to set RemoteArc up in one AI, or for Claude Code's cloud sessions, for a reader who stays in the
 * documentation. The website draws the steps of the install page in it, so they are
 * written once, and names the install page as the one for search engines.
 */
export const CLIENT_GUIDES: DocTopic[] = [
  ...aiGuides,
  {
    slug: "claude-cloud",
    client: "claude-cloud",
    group: "start",
    title: {
      en: "Follow Claude Code cloud sessions in RemoteArc",
      zh: "在 RemoteArc 里跟进 Claude Code 云端会话",
    },
    description: {
      en: "Install the RemoteArc plugin in Claude once. Your cloud sessions then show up in Agents.",
      zh: "在 Claude 里装一次 RemoteArc 插件，云端会话就会出现在 Agents 里。",
    },
  },
];
