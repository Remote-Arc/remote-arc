import type { DocSection } from "../catalog.js";

/** RemoteArc's mission and values, for the rest of the docs to link to
 * (the website's /mission says the same at length). Each product line is
 * true of the product as it ships; keep it so. */
export const missionAndValuesSections: DocSection[] = [
  {
    heading: { en: "Our mission", zh: "我们的使命" },
    text: {
      en: "No wall between your AI and your computers. RemoteArc wants to be the bridge you trust between you, the AI you use and every computer you own, and we keep improving it release by release.",
      zh: "让你的 AI 和电脑之间不再隔着一堵墙。RemoteArc 想做你最信得过的那座桥，连接你、你用的 AI 和你的每一台电脑，并且一版一版持续改进。",
    },
  },
  {
    heading: { en: "What we value", zh: "我们看重什么" },
    text: {
      en: "Saving time matters, but not more than safety. Three values decide how RemoteArc behaves:",
      zh: "省时间很重要，但安全更重要。RemoteArc 的行为由三条价值观决定：",
    },
    list: {
      items: [
        {
          en: "Safety from day one: RemoteArc was designed for AI that touches real files and real computers, across what the AI may reach, what it does, what it leaves behind and how you undo it.",
          zh: "从第一天起重视安全：RemoteArc 从一开始就是为会碰到真实文件和真实电脑的 AI 设计的，管好 AI 能碰到什么、做了什么、留下了什么，以及怎么撤销。",
        },
        {
          en: "A person in the loop, by design: even when letting the AI do everything would be faster, the steps that matter come to you before they happen.",
          zh: "刻意让人留在决策环里：哪怕让 AI 包办一切会更快，要紧的步骤也会在发生之前先交给你决定。",
        },
        {
          en: "Trust you can check: you can watch the AI work, what it did is recorded, and the source code of our Agent is public.",
          zh: "信任要看得见：AI 的工作实时可见，做过的事有记录，RemoteArc Agent 的源码是公开的。",
        },
      ],
    },
  },
  {
    heading: { en: "How the product keeps them", zh: "产品如何做到" },
    text: {
      en: "These are behaviours of the product today, described in the pages linked below:",
      zh: "下面这些都是产品今天的实际行为，详情见文末链接的页面：",
    },
    list: {
      items: [
        {
          en: "When Arc, a routine or an agent works without you, a step that sends, buys, deletes or posts waits for your OK, with a notice on your phone.",
          zh: "Arc、例程或 Agent 在你不在场时工作，凡是发送、购买、删除或发布的步骤，都会先等你点头，并推送到你的手机。",
        },
        {
          en: "When a step needs a person, such as signing in, the AI asks you, and the notice opens that computer in Live Desktop.",
          zh: "遇到只能由人来做的步骤（比如登录），AI 会请你来做，通知会在实时桌面里打开那台电脑。",
        },
        {
          en: "A password or key the AI needs is entered in RemoteArc; the AI gets only a one-time handle.",
          zh: "AI 需要的密码或密钥由你在 RemoteArc 里输入，AI 只拿到一个一次性的引用。",
        },
        {
          en: "Password managers and the system's password prompts are hidden from every screenshot an AI takes and never take its input.",
          zh: "密码管理器和系统密码框，在 AI 拍下的每一张截图里都会被遮住，也不接受 AI 的任何输入。",
        },
        {
          en: "You can pause the AI from Live Desktop at any moment; it stops at its next step until you resume it.",
          zh: "你随时可以在实时桌面里暂停 AI，它会在下一步停下，直到你恢复。",
        },
        {
          en: "Each computer keeps its own tools, trusted folders and Local Undo.",
          zh: "每台电脑都有自己的工具开关、受信任文件夹和本地撤销。",
        },
      ],
    },
  },
];
