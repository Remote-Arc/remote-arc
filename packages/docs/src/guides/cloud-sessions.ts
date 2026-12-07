import type { DocSection } from "../catalog.js";

/** How an AI that runs in the cloud, such as Claude Code on the web, uses your own computers. */
export const cloudSessionSections: DocSection[] = [
  {
    heading: {
      en: "Why a cloud session needs your computer",
      zh: "云端会话为什么需要你的电脑",
    },
    text: {
      en: "A cloud session, such as Claude Code on the web or a Codex cloud task, runs on a machine the AI provider manages. You can start one from your phone, run several at once and close your laptop while they work. That machine is not yours, though: your files, simulators, signed-in apps and office network are not on it.",
      zh: "云端会话（比如 Claude Code 网页版或 Codex 云端任务）运行在 AI 服务商管理的机器上。你可以在手机上直接开始，同时开好几个，合上笔记本它们也照常运行。但那台机器不是你的：你的文件、模拟器、已登录的软件和公司内网都不在上面。",
    },
    paragraphs: [
      {
        en: "Connect Remote Arc, and the session uses your own Mac, Windows and Linux computers for the steps that need them, while the rest of the work stays in the cloud.",
        zh: "接上 Remote Arc 后，需要电脑的步骤用你自己的 Mac、Windows 和 Linux 电脑完成，其余工作照样在云端进行。",
      },
    ],
  },
  {
    heading: {
      en: "Three ways to work from your phone",
      zh: "在手机上让 AI 干活的三种方式",
    },
    text: {
      en: "Each has its place. They differ in where the AI runs and what it can reach.",
      zh: "三种方式各有用处，区别在于 AI 在哪里运行、能用到什么。",
    },
    list: {
      items: [
        {
          en: "Remote Control in Claude Code: the session runs on your computer and your phone steers it. The computer has to stay on with the claude process running. If it sleeps or loses its connection, the session waits until it is back.",
          zh: "Claude Code 的 Remote Control：会话在你的电脑上运行，手机负责遥控。电脑要一直开着，claude 进程也要一直运行；电脑睡眠或断网时，会话会等它恢复后再继续。",
        },
        {
          en: "A cloud session on its own: it runs in the cloud and keeps going with your laptop closed, but it cannot reach anything on your computers.",
          zh: "只用云端会话：它在云端运行，合上笔记本也照常工作，但碰不到你电脑上的任何东西。",
        },
        {
          en: "A cloud session with Remote Arc: the AI runs in the cloud and uses your computers through Remote Arc when a step needs them. If a computer is offline, only the steps that need it are held up.",
          zh: "云端会话加 Remote Arc：AI 在云端运行，某一步需要电脑时，通过 Remote Arc 去用。电脑离线时，只有用到它的步骤会受影响。",
        },
      ],
    },
  },
  {
    heading: {
      en: "Connect Remote Arc to Claude Code on the web",
      zh: "在 Claude Code 网页版里接上 Remote Arc",
    },
    text: {
      en: "Cloud sessions use the connectors on your Claude account, so you add Remote Arc once.",
      zh: "云端会话使用你 Claude 账号里的连接器，所以 Remote Arc 只需要添加一次。",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "Pair the computer with Remote Arc and turn on what the work needs: files, the terminal, or desktop control on Pro and Max.",
          zh: "用 Remote Arc 配对这台电脑，并开启工作需要的权限：文件、终端，或者 Pro 和 Max 上的桌面控制。",
        },
        {
          en: "In Claude, open Customize → Connectors, add a custom connector with the URL https://mcp.remotearc.app/mcp and sign in to Remote Arc.",
          zh: "在 Claude 中打开 Customize → Connectors，添加一个自定义连接器，地址填 https://mcp.remotearc.app/mcp，然后登录 Remote Arc。",
        },
        {
          en: "Start a new session at claude.ai/code or in the Code tab of the Claude app. Connectors are read when a session starts, so sessions that were already open do not see Remote Arc.",
          zh: "在 claude.ai/code 或 Claude App 的 Code 标签里开一个新会话。连接器在会话开始时读取，之前已经开着的会话看不到 Remote Arc。",
        },
        {
          en: "Name the computer in your request, for example “on my Mac mini”.",
          zh: "在请求里说明用哪台电脑，比如“在我的 Mac mini 上”。",
        },
      ],
    },
    note: {
      en: "The session reaches only the computers and permissions you allowed in Remote Arc. The Remote Arc Agent checks them on the computer for every request.",
      zh: "会话只能使用你在 Remote Arc 里允许的电脑和权限，电脑上的 Remote Arc Agent 会在每次请求时检查。",
    },
  },
  {
    heading: {
      en: "Use it from Codex cloud tasks",
      zh: "在 Codex 云端任务里使用",
    },
    text: {
      en: "Codex cloud tasks in ChatGPT can use Remote Arc too. Connect Remote Arc to your ChatGPT account, then start a task with Work in › Cloud on the web or in the desktop app, or open Codex on your phone, and name the computer in your request.",
      zh: "ChatGPT 里的 Codex 云端任务也能使用 Remote Arc。先把 Remote Arc 连接到你的 ChatGPT 账号，然后在网页版或桌面应用里选择 Work in › Cloud 开始任务，或在手机上打开 Codex，并在请求里说明用哪台电脑。",
    },
  },
  {
    heading: {
      en: "Example: fix it in the cloud, test it on your Mac mini",
      zh: "例子：在云端修好，在 Mac mini 上测试",
    },
    text: {
      en: "From the Claude app on your phone, start a session: “Fix the sign-in bug, then run the app in the iPhone simulator on my Mac mini and send me screenshots.”",
      zh: "在手机上的 Claude App 里开一个会话：“修好登录 bug，然后在我的 Mac mini 上用 iPhone 模拟器运行这个应用，把截图发给我。”",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "The session edits the code and runs the tests in the cloud, then pushes a branch.",
          zh: "会话在云端改代码、跑测试，然后推送一个分支。",
        },
        {
          en: "Through Remote Arc, it checks out the branch on the Mac mini, builds the app and opens it in the simulator.",
          zh: "通过 Remote Arc，它在 Mac mini 上检出这个分支、构建应用，并在模拟器里打开。",
        },
        {
          en: "It takes the screenshots with computer use. On your phone, you can watch it in Live Desktop, pause it or take over.",
          zh: "它用 Computer Use 截图。你可以在手机上用实时桌面看着，随时暂停或接管。",
        },
        {
          en: "The screenshots and the build log come back to the session on your phone.",
          zh: "截图和构建日志回到你手机上的会话里。",
        },
      ],
    },
    note: {
      en: "Computer use and Live Desktop are included with Pro and Max. Free accounts can try them with the Pro trial.",
      zh: "Computer Use 和实时桌面包含在 Pro 和 Max 中，Free 账号可以通过 Pro 试用体验。",
    },
  },
  {
    heading: {
      en: "Keep the computer available",
      zh: "让电脑随时可用",
    },
    text: {
      en: "Remote Arc cannot reach a computer that is off or asleep, so the computer has to be on when a step needs it. You do not need to keep a terminal or an app open.",
      zh: "Remote Arc 连不上关机或睡眠中的电脑，所以需要它的那一步，电脑得开着。但你不用一直开着终端或哪个应用。",
    },
    list: {
      items: [
        {
          en: "The Remote Arc Agent runs in the background and starts when you sign in to the computer.",
          zh: "Remote Arc Agent 在后台运行，登录电脑后自动启动。",
        },
        {
          en: "A routine can keep the computer awake while it runs. It cannot wake a computer that is asleep or turn one on.",
          zh: "Routine 运行期间可以让电脑保持唤醒，但不能唤醒已经睡眠的电脑，也不能远程开机。",
        },
        {
          en: "The Dashboard and the phone app show which computers are online.",
          zh: "Dashboard 和手机 App 会显示哪些电脑在线。",
        },
      ],
    },
  },
];
