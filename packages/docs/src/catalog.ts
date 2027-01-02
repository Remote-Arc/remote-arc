import { reviewedDocTopics } from "./documentation-review.js";
import { commandsSections } from "./guides/commands.js";
import { connectSections } from "./guides/connect.js";
import { filesSections } from "./guides/files.js";
import { permissionsSections } from "./guides/permissions.js";
import { securitySections } from "./guides/security-and-data.js";
import { fixAProblemSections } from "./guides/fix-a-problem.js";
import { installSections } from "./guides/install.js";
import { installAppSections } from "./guides/install-app.js";
import { deviceFleetSections } from "./guides/device-fleet.js";
import { computerUseSections } from "./guides/computer-use.js";
import { agentLeadSections } from "./guides/agent-lead.js";
import { agentOrchestrationSections } from "./guides/agent-orchestration.js";
import { appsSections } from "./guides/apps.js";
import { tasksSections } from "./guides/tasks.js";
import { skillsSections } from "./guides/skills.js";
import { arcSections } from "./guides/arc.js";
import { arcWebTopic } from "./guides/arc-web.js";
import { usageAndCostsSections } from "./guides/usage-and-costs.js";
import { missionAndValuesSections } from "./guides/mission-and-values.js";
import { claudeDirectoryTopic } from "./guides/claude-directory.js";
import { twoStepSignInTopic } from "./guides/two-step-sign-in.js";
import { CLIENT_GUIDES, type InstallGuide } from "./client-guides.js";
import { platformDocTopics } from "./platform-docs.js";
import { REFERENCE_TOPICS } from "./reference-docs.js";
export type DocCopy = { en: string; zh: string };
/** A command to run, with what it needs. */
export type DocCommand = { text: string; note?: DocCopy };
export const DOC_SYSTEMS = ["macos", "windows", "linux"] as const;
export type DocSystem = (typeof DOC_SYSTEMS)[number];
/**
 * One heading of a documentation article. `says` stands under it, then `text`, the
 * opening paragraph; the
 * `downloads`, a `command` and a `prompt` follow it, then the `table`, the `list` (numbered when
 * `ordered`) and any further `paragraphs`, which may lead to one more command, `after`.
 * `note` renders last as a short callout for limits or caveats.
 *
 * Copy may hold `code`, **the name of a button** and [a link](/docs/files).
 */
export type DocSection = {
  heading: DocCopy;
  text: DocCopy;
  /** The desktop app's buttons, for a Mac and for Windows. */
  downloads?: true;
  /** The same command everywhere, or one for each system. */
  command?: DocCommand | Record<DocSystem, DocCommand>;
  /** Something to ask the AI, with a button that copies it. */
  prompt?: DocCopy;
  after?: DocCommand;
  /** The words by which the reader knows the problem: a part of the message their AI reads. */
  says?: string;
  /** Two columns: what is asked, and the answer. */
  table?: { head: [DocCopy, DocCopy]; rows: [DocCopy, DocCopy][] };
  list?: { ordered?: boolean; items: DocCopy[] };
  paragraphs?: DocCopy[];
  note?: DocCopy;
  /** A drawn figure after the opening paragraph, rendered by the website. */
  figure?: "agent-permissions";
};
export type DocTopic = {
  slug: string;
  group: "start" | "work" | "understand" | "reference";
  reference?: { en: string; zh?: string };
  /** The install page that has this guide's steps (client-guides.ts). */
  client?: InstallGuide;
  listed?: boolean;
  title: DocCopy;
  description: DocCopy;
  legacyIds?: string[];
  sections?: DocSection[];
  links?: string[][];
};
/** The address of a section on its page, the same in both languages. */
export const docSectionId = (section: DocSection) =>
  section.heading.en
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
/** The words without their marks. */
const plain = (text: string) =>
  text
    .replace(/\[([^\]]+)\]\([^)]+\)/g, "$1")
    .replace(/\*\*([^*]+)\*\*/g, "$1")
    .replaceAll("`", "");
/** The commands of a section, each once. */
export function docCommands(section: DocSection): DocCommand[] {
  const { command, after } = section;
  const all = [...(command ? ("text" in command ? [command] : Object.values(command)) : []), after];
  return all.filter(
    (item, at): item is DocCommand =>
      Boolean(item) && all.findIndex((other) => other?.text === item!.text) === at,
  );
}
/** Plain text of a whole section, for search engines and checks. */
export function docSectionText(section: DocSection, language: keyof DocCopy): string {
  return [
    section.says ?? "",
    section.text[language],
    ...docCommands(section).flatMap((command) => [command.text, command.note?.[language] ?? ""]),
    section.prompt?.[language] ?? "",
    ...(section.table?.rows || []).flat().map((cell) => cell[language]),
    ...(section.list?.items || []).map((item) => item[language]),
    ...(section.paragraphs || []).map((paragraph) => paragraph[language]),
    section.note?.[language] ?? "",
  ]
    .filter(Boolean)
    .map(plain)
    .join(" ");
}
export const DOC_TOPICS: DocTopic[] = [
  ...reviewedDocTopics(
    platformDocTopics([
      {
        slug: "install",
        group: "start",
        title: { en: "Install on a computer", zh: "装到电脑上" },
        description: {
          en: "Let your AI work on this computer. It takes about two minutes.",
          zh: "让 AI 能在这台电脑上工作，大约两分钟。",
        },
        sections: installSections,
      },
      {
        slug: "install-app",
        group: "start",
        title: { en: "Phone and web app", zh: "手机和网页应用" },
        description: {
          en: "Approve what AI asks, follow its work and pause it, away from your desk.",
          zh: "不在电脑前，也能批准 AI 的请求、跟进它的工作，或让它暂停。",
        },
        sections: installAppSections,
      },
      {
        slug: "connect",
        group: "start",
        title: {
          en: "Connect your AI",
          zh: "连接你的 AI",
        },
        description: {
          en: "Let the AI you already use work with your computer and your Apps.",
          zh: "让你正在用的 AI 能使用你的电脑和应用。",
        },
        sections: connectSections,
      },
      {
        slug: "devices",
        group: "start",
        title: { en: "What your AI may do", zh: "AI 能做什么" },
        description: {
          en: "Let an AI do what you want on each computer, and nothing more.",
          zh: "让 AI 在每台电脑上只做你允许的事。",
        },
        sections: permissionsSections,
      },
      {
        slug: "device-fleet",
        group: "work",
        title: {
          en: "Intelligent device fleet",
          zh: "智能设备调度",
        },
        description: {
          en: "Match work to the right computer using permissions, capabilities and current load.",
          zh: "依据权限、能力和当前负载，为工作匹配合适的电脑。",
        },
        sections: deviceFleetSections,
        links: [
          ["/docs/devices", "Device setup", "设备配置"],
          ["/docs/tasks", "Tasks and routines", "任务与例程"],
        ],
      },
      {
        slug: "apps",
        group: "work",
        title: {
          en: "Apps and account connections",
          zh: "Apps 与账号连接",
        },
        description: {
          en: "Connect once, then use the available tools from your AI.",
          zh: "连接一次，在 AI 中使用账号已授权的工具。",
        },
        sections: appsSections,
        links: [
          ["/integrations", "Explore Apps", "查看应用目录"],
          ["/docs/usage-and-costs", "Usage and costs", "用量与费用"],
        ],
      },
      {
        slug: "files",
        group: "work",
        title: { en: "Files and Undo", zh: "文件与撤销" },
        description: {
          en: "Let your AI find, read and change files, and take back what you did not want.",
          zh: "让 AI 找文件、读文件、改文件；不想要的改动可以收回。",
        },
        sections: filesSections,
      },
      {
        slug: "processes",
        group: "work",
        title: { en: "Commands", zh: "命令" },
        description: {
          en: "Let your AI run commands for you, the quick ones and those that take hours.",
          zh: "让 AI 替你运行命令，几秒的和几小时的都行。",
        },
        sections: commandsSections,
      },
      {
        slug: "browser",
        group: "work",
        title: {
          en: "Browser tabs",
          zh: "浏览器标签页",
        },
        description: {
          en: "Let the AI work on sites you allow in your browser, or share a single tab read-only.",
          zh: "让 AI 在你允许的网站上操作你的浏览器，或只读共享单个标签页。",
        },
        legacyIds: ["browser"],
      },
      {
        slug: "computer-use",
        group: "work",
        title: {
          en: "Computer use",
          zh: "Computer Use（桌面控制）",
        },
        description: {
          en: "Let your AI see a computer's screen and use its mouse and keyboard, for apps with no other way in.",
          zh: "让 AI 查看电脑屏幕并使用鼠标和键盘，完成没有其他接入方式的应用操作。",
        },
        sections: computerUseSections,
        links: [
          ["/docs/devices", "Devices and permissions", "设备与权限"],
          ["/docs/browser", "Browser tabs", "浏览器标签页"],
          ["/docs/tools?group=desktop", "Computer use tools", "Computer Use 工具"],
        ],
      },
      {
        slug: "agent-lead",
        group: "work",
        title: { en: "Agent Lead", zh: "Agent 管家" },
        description: {
          en: "Talk to one agent. It plans the work, opens the agents it needs and brings the result back to you.",
          zh: "只跟一个 Agent 说话。它来安排计划、开出需要的 Agent，再把结果带回来给你。",
        },
        sections: agentLeadSections,
        links: [
          ["/agents", "Agents", "Agents"],
          ["/docs/agent-orchestration", "Agent Orchestration", "Agent 编排"],
          ["/docs/devices", "Devices and permissions", "设备与权限"],
        ],
      },
      {
        slug: "agent-orchestration",
        group: "work",
        title: {
          en: "Agent Orchestration",
          zh: "Agent 编排",
        },
        description: {
          en: "Run your coding agents on your computers from the Dashboard, several at once, each in its own Git worktree or in the folder itself.",
          zh: "在 Dashboard 中把你的编程 Agent 运行在你的电脑上，可以同时运行多个，每个都在独立的 Git worktree 中，或直接在文件夹中工作。",
        },
        sections: agentOrchestrationSections,
        links: [
          ["/agents", "Agents", "Agents"],
          ["/docs/agent-lead", "Agent Lead", "Agent 管家"],
          ["/docs/devices", "Devices and permissions", "设备与权限"],
          ["/docs/usage-and-costs", "Usage and costs", "用量与费用"],
        ],
      },
      {
        slug: "tasks",
        group: "work",
        title: {
          en: "Tasks and Routines",
          zh: "任务与例程",
        },
        description: {
          en: "One-off tasks and repeating routines, created and managed through conversation.",
          zh: "通过对话创建和管理一次性任务与重复例程。",
        },
        links: [["/docs/long-running-work", "Long-running work guide", "持续工作指南"]],
        sections: tasksSections,
      },
      {
        slug: "skills",
        group: "understand",
        title: {
          en: "Skills",
          zh: "技能",
        },
        description: {
          en: "Use reusable cloud-hosted guidance with the execution tools you have authorized.",
          zh: "在已授权的执行工具上，使用可复用的云端技能指引。",
        },
        sections: skillsSections,
      },
      {
        slug: "arc",
        group: "understand",
        title: {
          en: "Arc and AI agents",
          zh: "Arc 与 AI Agent",
        },
        description: {
          en: "Use Arc, your hosted personal agent for apps, computers and persistent work.",
          zh: "使用 Arc：连接应用、电脑和持续工作的托管个人 Agent。",
        },
        sections: arcSections,
        links: [
          ["/arc", "Explore Arc", "了解 Arc"],
          ["/docs/arc-web", "How Arc uses the web", "Arc 怎么上网"],
          ["/docs/slack", "Use Arc in Slack", "在 Slack 中使用 Arc"],
          ["/roadmap", "Product roadmap", "产品路线图"],
        ],
      },
      arcWebTopic,
      {
        slug: "usage-and-costs",
        group: "understand",
        title: {
          en: "Usage and costs",
          zh: "用量与费用",
        },
        description: {
          en: "Understand your RemoteArc allowance and any separate app charges.",
          zh: "了解 RemoteArc 额度，以及应用可能产生的独立费用。",
        },
        sections: usageAndCostsSections,
        links: [
          [
            "https://docs.dev.runwayml.com/guides/pricing/",
            "Runway API pricing",
            "Runway API 计费",
          ],
          [
            "https://developers.google.com/workspace/tools-safety",
            "Google Workspace quotas",
            "Google Workspace 额度规则",
          ],
          ["/pricing", "RemoteArc plans", "RemoteArc 套餐"],
        ],
      },
      {
        slug: "mission-and-values",
        group: "understand",
        title: {
          en: "Mission and values",
          zh: "使命与价值观",
        },
        description: {
          en: "What RemoteArc is for, what it values, and how the product keeps a person in the loop.",
          zh: "RemoteArc 为什么存在、看重什么，以及产品如何让人始终参与决策。",
        },
        sections: missionAndValuesSections,
        links: [
          ["/mission", "Our mission", "我们的使命"],
          ["/docs/computer-use", "Computer use", "Computer Use（桌面控制）"],
          ["/trust", "Trust center", "信任中心"],
        ],
      },
      {
        slug: "security",
        group: "understand",
        title: { en: "Security and your data", zh: "安全与你的数据" },
        description: {
          en: "Know who can reach your computer and what passes through us, and close the door when you want.",
          zh: "清楚谁能连上你的电脑、哪些内容会经过我们，随时可以关上门。",
        },
        sections: securitySections,
        links: [
          ["/docs/two-step-sign-in", "Two-step sign-in", "两步登录"],
          ["/security-model", "Security model", "安全模型"],
        ],
      },
      twoStepSignInTopic,
      {
        slug: "architecture",
        group: "understand",
        title: {
          en: "Architecture",
          zh: "系统架构",
        },
        description: {
          en: "Follow a request through MCP, the cloud relay and the local execution core.",
          zh: "了解请求如何经过 MCP、云端 Relay 和本地执行核心。",
        },
        legacyIds: [
          "routing",
          "architecture-deep",
          "architecture-trust",
          "architecture-task",
          "architecture-persistence",
          "architecture-data",
          "architecture-limits",
        ],
      },
      {
        slug: "troubleshooting",
        group: "start",
        title: {
          en: "Fix a problem",
          zh: "解决问题",
        },
        description: {
          en: "Find the message you got and get back to work. The most common ones come first.",
          zh: "找到你看到的提示，照着做就能继续。最常见的排在最前。",
        },
        sections: fixAProblemSections,
      },
      {
        slug: "reference",
        group: "understand",
        title: {
          en: "Complete reference",
          zh: "完整参考",
        },
        description: {
          en: "Read the original detailed product guide in one place.",
          zh: "在同一页面查看完整的产品操作参考。",
        },
      },
    ]),
  ),
  ...CLIENT_GUIDES,
  ...REFERENCE_TOPICS,
];
/**
 * Pages that open at their address and are named nowhere: in no menu, search,
 * "Next guide", sitemap or search engine. Move one to DOC_TOPICS to list it.
 * claude-directory waits until Claude's connector directory lists RemoteArc.
 */
export const UNLISTED_DOC_TOPICS: DocTopic[] = [claudeDirectoryTopic];
const EVERY_TOPIC = [...DOC_TOPICS, ...UNLISTED_DOC_TOPICS];
/** Every page that opens. */
export const DOC_PATHS = EVERY_TOPIC.map((topic) => "/docs/" + topic.slug);
export const docTopic = (path: string) =>
  EVERY_TOPIC.find((topic) => "/docs/" + topic.slug === path);
