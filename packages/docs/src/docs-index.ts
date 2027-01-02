import { DOC_TOPICS, docTopic, type DocCopy } from "./catalog.js";

/**
 * The list beside every guide, and the order of "Previous" and "Next": what someone
 * wants to do, first things first. A guide's name here is short; its own title may
 * say more.
 */
export type DocsEntry = { path: string; title: DocCopy; about?: DocCopy };
export type DocsGroup = { id: string; title: DocCopy; entries: DocsEntry[] };

const copy = (en: string, zh: string): DocCopy => ({ en, zh });
const guide = (slug: string, title?: DocCopy): DocsEntry => {
  const topic = docTopic("/docs/" + slug);
  if (!topic) throw new Error("No guide at /docs/" + slug);
  return { path: "/docs/" + slug, title: title ?? topic.title, about: topic.description };
};
const page = (path: string, title: DocCopy, about?: DocCopy): DocsEntry => ({ path, title, about });

export const DOCS_INDEX: DocsGroup[] = [
  {
    id: "start",
    title: copy("Get started", "开始使用"),
    entries: [
      guide("connect", copy("Connect your AI", "连接你的 AI")),
      guide("install", copy("Install on a computer", "装到电脑上")),
      guide("start-here", copy("How RemoteArc works", "RemoteArc 怎么工作")),
      guide("install-app"),
      guide("troubleshooting"),
    ],
  },
  {
    id: "ai",
    title: copy("Your AI", "你的 AI"),
    entries: [
      guide("chatgpt", copy("ChatGPT", "ChatGPT")),
      guide("claude", copy("Claude", "Claude")),
      guide("cursor", copy("Grok Build", "Grok Build")),
      guide("gemini", copy("Gemini", "Gemini")),
      guide("antigravity", copy("Antigravity", "Antigravity")),
      guide("claude-cloud", copy("Claude Code cloud sessions", "Claude Code 云端会话")),
      guide("codex", copy("Codex", "Codex")),
      guide("cloud-sessions", copy("AI in the cloud", "在云端运行的 AI")),
    ],
  },
  {
    id: "computers",
    title: copy("Your computers", "你的电脑"),
    entries: [
      guide("devices"),
      guide("files"),
      guide("processes"),
      guide("browser", copy("Browser", "浏览器")),
      guide("computer-use", copy("Screen, mouse and keyboard", "屏幕、鼠标和键盘")),
      guide("device-fleet", copy("Several computers", "多台电脑")),
      page("/docs/install#update-or-remove-it", copy("Update or remove", "更新或移除")),
    ],
  },
  {
    id: "agents",
    title: copy("Agents", "Agents"),
    entries: [
      guide("agent-lead", copy("Agent Lead", "Agent 管家")),
      guide("agent-orchestration", copy("Agent Orchestration", "Agent 编排")),
    ],
  },
  {
    id: "arc",
    title: copy("Arc", "Arc"),
    entries: [
      guide("arc", copy("Work with Arc", "使用 Arc")),
      guide("arc-web", copy("Arc on the web", "Arc 上网")),
      guide("apps", copy("Apps", "应用")),
      guide("tasks", copy("Tasks and routines", "任务与例程")),
      guide("skills", copy("Skills", "技能")),
      guide("slack", copy("Slack", "Slack")),
      guide("memory", copy("Memory", "记忆")),
    ],
  },
  {
    id: "account",
    title: copy("Account and security", "账号与安全"),
    entries: [
      guide("usage-and-costs", copy("Usage and costs", "用量与费用")),
      guide("payments"),
      guide("trust"),
      guide("security"),
      guide("two-step-sign-in"),
    ],
  },
  {
    id: "reference",
    title: copy("Reference", "参考"),
    entries: [
      guide("tools", copy("All tools", "全部工具")),
      page("/docs/mcp", copy("MCP address and access", "MCP 地址与权限")),
      page("/docs/long-running-work", copy("Work that takes long", "长时间的工作")),
      guide("architecture", copy("Architecture", "架构")),
      guide("security-policy", copy("Security policy", "安全策略")),
    ],
  },
];

const ENTRIES = DOCS_INDEX.flatMap((group) => group.entries.map((entry) => ({ entry, group })));

/** The group a page stands in, or undefined for one the list does not name. */
export const docsGroupOf = (path: string) =>
  ENTRIES.find((item) => item.entry.path === path)?.group;

/** The guides before and after one, in the order of the list. A part of a guide is none. */
export function docsBeside(path: string) {
  const guides = ENTRIES.filter((item) => !item.entry.path.includes("#"));
  const at = guides.findIndex((item) => item.entry.path === path);
  return at < 0 ? {} : { previous: guides[at - 1]?.entry, next: guides[at + 1]?.entry };
}

/** Guides the list leaves out on purpose are still found by the search and by their address. */
export const UNNAMED_GUIDES = DOC_TOPICS.filter(
  (topic) => topic.listed !== false && !docsGroupOf("/docs/" + topic.slug),
).map((topic) => topic.slug);
