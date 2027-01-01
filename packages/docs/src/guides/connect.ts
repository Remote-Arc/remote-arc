import { FIRST_ASK } from "../first-ask.js";
import type { DocCopy, DocSection } from "../catalog.js";

const copy = (en: string, zh: string): DocCopy => ({ en, zh });
const MCP_ADDRESS = "https://mcp.remotearc.app/mcp";

/** /docs/connect: an AI the reader already uses, from nothing to a first answer. */
export const connectSections: DocSection[] = [
  {
    heading: copy("Add RemoteArc to your AI", "把 RemoteArc 加到你的 AI 里"),
    text: copy(
      "Each AI has a few steps of its own. Its guide shows them with pictures.",
      "每个 AI 的步骤不太一样。各自的指南里有图。",
    ),
    list: {
      items: [
        copy(
          "[ChatGPT](/docs/chatgpt): install the published RemoteArc plugin.",
          "[ChatGPT](/docs/chatgpt)：安装已经上架的 RemoteArc 插件。",
        ),
        copy(
          "[Claude](/docs/claude): add RemoteArc as a custom connector. The address is filled in for you.",
          "[Claude](/docs/claude)：把 RemoteArc 添加为自定义连接器，地址已经替你填好。",
        ),
        copy(
          "[Grok Build](/docs/cursor), [Antigravity](/docs/antigravity) and [Codex](/docs/codex): add it as an MCP server.",
          "[Grok Build](/docs/cursor)、[Antigravity](/docs/antigravity) 和 [Codex](/docs/codex)：添加为 MCP 服务器。",
        ),
        copy(
          "[Gemini](/docs/gemini): add it as a custom connector. Whether Gemini offers this depends on your Google account.",
          "[Gemini](/docs/gemini)：添加为自定义连接器。Gemini 有没有这一项，取决于你的 Google 账号。",
        ),
        copy(
          "[An AI that runs in the cloud](/docs/cloud-sessions), such as Claude Code on the web.",
          "[在云端运行的 AI](/docs/cloud-sessions)，例如 Claude Code 网页版。",
        ),
      ],
    },
  },
  {
    heading: copy("Use it in Claude Code", "在 Claude Code 里用"),
    text: copy(
      "Once a Mac or Linux computer is connected to RemoteArc, one press does it: in AI connections open Claude Code, then press Add beside that computer. Where Claude Code is not on it yet, the same row installs it and signs you in first. Or run this in a terminal. It adds RemoteArc to Claude Code in every folder on that computer.",
      "Mac 或 Linux 电脑连上 RemoteArc 后，可以一键添加：在 AI 连接里打开 Claude Code，再点那台电脑旁边的“添加”。那台电脑上还没有 Claude Code 时，同一行会先帮你安装并登录。也可以在终端里运行这条命令。这台电脑上，每个文件夹里的 Claude Code 都会有 RemoteArc。",
    ),
    command: { text: "claude mcp add --transport http --scope user remotearc " + MCP_ADDRESS },
    paragraphs: [
      copy(
        "Then sign in. Your browser opens RemoteArc, where you allow it. Without a browser, as over SSH, the command prints a link: open it anywhere, then paste the address you end up at back into the terminal. In Claude Code itself, `/mcp` does the same.",
        "然后登录。浏览器会打开 RemoteArc，在那里点允许。没有浏览器时（例如用 SSH），命令会显示一个链接：在任何设备上打开它，再把最后跳到的地址贴回终端。在 Claude Code 里输入 `/mcp` 也可以登录。",
      ),
    ],
    after: { text: "claude mcp login remotearc" },
    note: copy(
      "Added RemoteArc in Claude already? Claude Code has it too when you sign in there with the same claude.ai account, and `/mcp` lists it. It does not come along when Claude Code uses an API key.",
      "已经在 Claude 里加过 RemoteArc？用同一个 claude.ai 账号登录的 Claude Code 会自动带上，用 `/mcp` 就能看到。Claude Code 用 API key 时不会带上。",
    ),
  },
  {
    heading: copy("Any other AI", "其他 AI"),
    text: copy(
      "An AI that can add a remote MCP server can use RemoteArc. Give it this address. If it asks how to sign in, choose OAuth.",
      "能添加远程 MCP 服务器的 AI，都能使用 RemoteArc。把这个地址给它。如果它问用什么方式登录，选 OAuth。",
    ),
    command: { text: MCP_ADDRESS },
  },
  {
    heading: copy("Sign in and allow it", "登录并允许"),
    text: copy(
      "A RemoteArc page opens. Sign in, read what the AI asks for, and allow it. Use the same account for your computer, or your AI will not find it.",
      "会打开 RemoteArc 的页面。登录，看看这个 AI 要什么权限，再点允许。电脑也要用同一个账号，否则 AI 找不到它。",
    ),
    note: copy(
      "This lets the AI ask. What it may do on a computer is still decided on that computer.",
      "这一步只是允许 AI 提出请求。它在电脑上能做什么，仍然由那台电脑的设置决定。",
    ),
  },
  {
    heading: copy("Give it something to work with", "给它可以用的东西"),
    text: copy("One of these is enough to begin.", "先有一样就可以开始。"),
    list: {
      items: [
        copy(
          "A computer, for files, commands and programs: [install RemoteArc on it](/docs/install).",
          "一台电脑，用来处理文件、命令和程序：[在电脑上装好 RemoteArc](/docs/install)。",
        ),
        copy(
          "An App, such as GitHub or Slack: [connect your account](/docs/apps). No computer is needed for that.",
          "一个应用，例如 GitHub 或 Slack：[连接你的账号](/docs/apps)。这不需要电脑。",
        ),
      ],
    },
  },
  {
    heading: copy("Ask for something small", "让它做一件小事"),
    text: copy(
      "Start a new chat, so that the AI sees RemoteArc, and paste this.",
      "新开一个对话，这样 AI 才看得到 RemoteArc，再把这句话贴进去。",
    ),
    prompt: FIRST_ASK,
    paragraphs: [
      copy(
        "If it cannot see RemoteArc or finds no computer, [Fix a problem](/docs/troubleshooting#your-ai-finds-no-computer) says what to do.",
        "如果它看不到 RemoteArc，或者找不到电脑，看[解决问题](/docs/troubleshooting#your-ai-finds-no-computer)。",
      ),
    ],
  },
  {
    heading: copy("See and end connections", "查看和断开连接"),
    text: copy(
      "**AI connections** in the Dashboard lists every AI you have allowed. Ending one there takes its access away at once. Your computers stay connected to RemoteArc, and your other AIs go on working.",
      "Dashboard 的“AI 连接”里有你允许过的每个 AI。在那里断开，它马上就不能再访问。你的电脑仍然连着 RemoteArc，别的 AI 也照常使用。",
    ),
  },
];
