import type { DocSection } from "../catalog.js";

export const codexSections: DocSection[] = [
  {
    heading: {
      en: "Add RemoteArc in the Codex desktop app",
      zh: "在 Codex 桌面应用中添加 RemoteArc",
    },
    text: {
      en: "The Codex desktop app, CLI and IDE extension share one configuration, so adding RemoteArc in any of them makes it available in all three.",
      zh: "Codex 桌面应用、CLI 和 IDE 扩展共用同一份配置，在任意一个中添加 RemoteArc，三者都能使用。",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "Open Codex Settings → Integrations and MCP.",
          zh: "打开 Codex 设置 → Integrations and MCP。",
        },
        {
          en: "Add a Streamable HTTP server with the URL https://mcp.remotearc.app/mcp.",
          zh: "添加 Streamable HTTP 服务，地址填 https://mcp.remotearc.app/mcp。",
        },
        {
          en: "Complete the OAuth sign-in and approve the RemoteArc permissions you intend to use.",
          zh: "完成 OAuth 登录，并批准你打算使用的 RemoteArc 权限。",
        },
      ],
    },
  },
  {
    heading: { en: "Add it from the CLI", zh: "用 CLI 添加" },
    text: {
      en: "Once a Mac or Linux computer is connected to RemoteArc, one press does it: in AI connections open Codex, then press Add beside that computer. Where Codex is not on it yet, the same row installs it and signs you in first. Or add the server and sign in with two commands in a terminal:",
      zh: "Mac 或 Linux 电脑连上 RemoteArc 后，可以一键添加：在 AI 连接里打开 Codex，再点那台电脑旁边的“添加”。那台电脑上还没有 Codex 时，同一行会先帮你安装并登录。也可以在终端中用两条命令添加服务并登录：",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "codex mcp add remote-arc --url https://mcp.remotearc.app/mcp",
          zh: "codex mcp add remote-arc --url https://mcp.remotearc.app/mcp",
        },
        { en: "codex mcp login remote-arc", zh: "codex mcp login remote-arc" },
      ],
    },
    paragraphs: [
      {
        en: "Check the result with codex mcp list, or with /mcp inside a CLI chat. After you change permissions, or when new tools become available, refresh the connection so Codex sees them.",
        zh: "用 codex mcp list，或在 CLI 对话中输入 /mcp 查看结果。修改权限或有新工具时，刷新连接让 Codex 看到最新状态。",
      },
    ],
    note: {
      en: "Computer tools need two things: a paired computer and an authorized AI connection. Authorizing Codex without pairing a computer leaves the computer tools unavailable.",
      zh: "电脑工具需要同时具备两样：已配对的电脑和已授权的 AI 连接。只授权 Codex 而没有配对电脑时，电脑工具不可用。",
    },
  },
];

export const slackSections: DocSection[] = [
  {
    heading: { en: "Install the bot and link your account", zh: "安装 Bot 并关联账号" },
    text: {
      en: "Using Arc in Slack takes two steps, because installing the bot in a workspace and linking your personal Arc account are separate.",
      zh: "在 Slack 中使用 Arc 需要两步，因为在工作区安装 Bot 和关联你个人的 Arc 账号是两件事。",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "In RemoteArc, open Apps → Slack and add the RemoteArc bot to your Slack workspace.",
          zh: "在 RemoteArc 中打开 Apps → Slack，把 RemoteArc Bot 添加到你的 Slack 工作区。",
        },
        {
          en: "Send the bot a message, open the account-linking prompt it replies with, and sign in to RemoteArc.",
          zh: "给 Bot 发一条消息，打开它回复的账号关联提示，然后登录 RemoteArc。",
        },
      ],
    },
    paragraphs: [
      {
        en: "Each Slack user links their own account. Whether you can install the bot depends on your workspace’s policy and the app’s distribution status.",
        zh: "每位 Slack 用户分别关联自己的账号。能否安装 Bot，取决于工作区的策略和应用的分发状态。",
      },
    ],
  },
  {
    heading: { en: "The bot and the Slack App are different", zh: "Bot 和 Slack 应用连接是两回事" },
    text: {
      en: "The bot is a way to talk to your hosted Arc agent. The Slack App connection is what authorizes supported Slack operations, such as searching or posting messages.",
      zh: "Bot 是你和托管 Arc Agent 对话的入口；Slack 应用连接则用于授权搜索消息、发送消息等支持的 Slack 操作。",
    },
    paragraphs: [
      {
        en: "Installing the bot does not connect anyone’s personal Apps or computers. Cloud App work needs no paired computer, while local files or commands still need an online device with the right permissions.",
        zh: "安装 Bot 不会把任何人的个人应用或电脑接进来。云端应用工作不需要配对电脑；本地文件或命令仍需要在线且权限正确的设备。",
      },
    ],
  },
  {
    heading: { en: "One thread per task", zh: "一个线程对应一项任务" },
    text: {
      en: "Messages in your direct conversation with the bot share one Arc conversation. To keep a separate task separate, start a Slack thread: each thread maps to its own Arc conversation, and replies in it keep its context.",
      zh: "你和 Bot 私信里的普通消息共用一个 Arc 对话。想让另一项任务独立，就开一个 Slack 线程：每个线程对应独立的 Arc 对话，在线程里回复会保留它的上下文。",
    },
    paragraphs: [
      {
        en: "Links from the bot open the matching work in RemoteArc. Mentioning the bot in a channel does not make your private App or computer results public; results are delivered to you privately.",
        zh: "Bot 返回的链接可以打开 RemoteArc 中对应的工作。在频道里提及 Bot 不会公开你私人应用或电脑的结果，结果会私下发给你。",
      },
    ],
  },
  {
    heading: { en: "Arc usage and failed requests", zh: "Arc 用量与失败的请求" },
    text: {
      en: "Slack requests use your linked Arc account: its selected model, Arc usage and per-task limits. Slack does not come with usage of its own and is not unlimited, and a Pro subscription does not remove per-task or provider limits. The free usage of a new account does not work in Slack.",
      zh: "Slack 请求使用你关联的 Arc 账号：它选择的模型、Arc 用量和单个任务上限。在 Slack 里用不会多出一份用量，也不是无限的；Pro 订阅也不会取消单个任务上限或服务商限制。新账号的免费用量不能在 Slack 里用。",
    },
    paragraphs: [
      {
        en: "If a request fails, check Settings → Usage and keep the Run ID and error code. When an action’s outcome is uncertain, look at the actual reply or linked result before asking again.",
        zh: "请求失败时，查看“设置 → 用量”，并保留 Run ID 和错误代码。操作结果不确定时，先查看实际回复或链接的结果，再决定是否重新请求。",
      },
    ],
  },
];
