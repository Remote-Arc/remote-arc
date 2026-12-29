import type { DocSection } from "../catalog.js";

/** RemoteArc's mission and values, for the rest of the docs to link to
 * (the website's /mission says the same at length). Each product line is
 * true of the product as it ships; keep it so. */
export const missionAndValuesSections: DocSection[] = [
  {
    heading: { en: "Our mission", zh: "我们的使命" },
    text: {
      en: "No wall between your AI and your computers. To keep up with AI, all you need is RemoteArc: bring the AI you like, or ask Arc, your personal agent. We want to be the bridge you trust between your AI and your devices, and we keep improving it release by release.",
      zh: "让你的 AI 和电脑之间不再隔着一堵墙。跟上 AI 时代，有 RemoteArc 就够了：带上你喜欢的 AI，或者直接找你的个人 Agent：Arc。我们想做你最信得过的那座桥，连接你的 AI 和你的设备，并且一版一版持续改进。",
    },
  },
  {
    heading: { en: "An assistant for everyone", zh: "给每一个人的助理" },
    text: {
      en: "We want a personal AI assistant to be easy for everyone. Having one should be as simple as sending a message, with nothing to learn and no code to write. You can tell Arc what you need, or let the AI you already chat with look after your computer.",
      zh: "我们想让个人智能助理唾手可得。有一个自己的助理，应该像发一条消息那么简单，不用学，也不用会写代码。你可以把想做的事告诉 Arc，也可以让平时聊天的那个 AI 来管你的电脑。",
    },
  },
  {
    heading: { en: "Our commitment", zh: "我们的承诺" },
    text: {
      en: "Experience first. Safety first. No trade-offs. Good protection should not get in your way; when it does, that is ours to fix.",
      zh: "体验第一。安全也第一。不做取舍。好的保护不该碍你的事；要是碍事了，该我们去改。",
    },
    list: {
      items: [
        {
          en: "Your passwords never reach the AI. They are encrypted before they leave your screen, and only your computer can open them.",
          zh: "你的密码到不了 AI 手里。它们在离开你的屏幕之前就已加密，只有你的电脑能解开。",
        },
        {
          en: "The keys of the apps you connect are stored encrypted and used only to work with those apps for you.",
          zh: "你接入的应用，密钥加密保存，只用来替你操作那个应用。",
        },
        {
          en: "We never sell your data. We do not use it for ads or to train AI models.",
          zh: "我们绝不出售你的数据，不拿它投广告，也不拿它训练 AI 模型。",
        },
        {
          en: "You choose what the AI may do on each computer. Those limits, Safety Guard and Undo come with every plan, Free too.",
          zh: "每台电脑上 AI 能做什么由你来选。这些权限、Safety Guard 和撤销，每个套餐都有，免费版也一样。",
        },
      ],
    },
  },
  {
    heading: { en: "What crosses the bridge", zh: "桥上走什么" },
    text: {
      en: "Nearly every model works with it. All it takes is an AI app that can use tools (MCP), such as ChatGPT, Claude, Gemini, Grok Build, Antigravity or Muse:",
      zh: "几乎所有模型都能用，只要你用的 AI 能接工具（MCP），比如 ChatGPT、Claude、Gemini、Grok Build、Antigravity 或 Muse：",
    },
    list: {
      items: [
        {
          en: "Agents: talk to one agent, and it puts your other coding agents to work on your computers.",
          zh: "Agent：你只跟一个 Agent 说话，它会让你的其他编程 Agent 在你的电脑上干活。",
        },
        {
          en: "Live Desktop: see any of your computers live, on your phone too, and take over whenever you like.",
          zh: "实时桌面：随时看到任何一台电脑的实时画面，在手机上也行，想接手就接手。",
        },
        {
          en: "Computer use: where an app has no connection, your AI looks at the screen and uses the mouse and keyboard.",
          zh: "Computer Use：应用没有接口时，AI 自己看屏幕，用鼠标和键盘来操作。",
        },
        {
          en: "Arc: your own agent. Ask it once, and it carries on while you are away, on a schedule if you like.",
          zh: "Arc：你自己的 Agent。交代一次，你不在它也接着做，还可以定时做。",
        },
      ],
    },
  },
  {
    heading: { en: "What we value", zh: "我们看重什么" },
    text: {
      en: "Three values decide how RemoteArc behaves:",
      zh: "RemoteArc 的行为由三条价值观决定：",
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
