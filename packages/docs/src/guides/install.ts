import { FIRST_ASK } from "../first-ask.js";
import type { DocSection } from "../catalog.js";

const SHELL = "curl -fsSL https://remotearc.app/install.sh | sh";

/** /docs/install: one computer, from nothing to a first answer. */
export const installSections: DocSection[] = [
  {
    heading: { en: "Install and start", zh: "安装并启动" },
    text: {
      en: "On a Mac or a Windows PC, download the app to the computer your AI should work on. RemoteArc is all in it, and you need no terminal.",
      zh: "在 Mac 或 Windows 上，把客户端下载到你想让 AI 使用的那台电脑。需要的都在里面，不用打开终端。",
    },
    downloads: true,
    list: {
      ordered: true,
      items: [
        {
          en: "Open what you downloaded. On a Mac, drag RemoteArc to Applications and open it there. If Windows asks whether to run it, press **More info**, then **Run anyway**.",
          zh: "打开下载的文件。在 Mac 上，把 RemoteArc 拖到“应用程序”，再从那里打开。Windows 如果问你要不要运行，点“更多信息”，再点“仍要运行”。",
        },
        {
          en: "Sign in with the account your AI uses. With another account, your AI will not find the computer.",
          zh: "用你的 AI 所用的同一个账号登录。换了账号，AI 就找不到这台电脑。",
        },
        {
          en: "The app connects this computer by itself. Go on to [Choose what your AI may do](#choose-what-your-ai-may-do).",
          zh: "客户端会自动连接这台电脑。接着看[选择 AI 能做什么](#choose-what-your-ai-may-do)。",
        },
      ],
    },
    note: {
      en: "The Mac app is for Apple silicon and Intel, the Windows app for x64. For a Windows PC with ARM, see [all downloads](/downloads#native-downloads).",
      zh: "Mac 客户端支持 Apple 芯片和 Intel，Windows 客户端支持 x64。ARM 版 Windows 请看[全部下载](/downloads#native-downloads)。",
    },
  },
  {
    heading: { en: "Or install from a terminal", zh: "或者用终端安装" },
    text: {
      en: "For Linux, a server, or if you prefer a terminal. Run this on the computer your AI should work on. It installs the newest version, checks the download and starts RemoteArc.",
      zh: "适合 Linux、服务器，或者更习惯终端的人。在你想让 AI 使用的那台电脑上运行，它会安装最新版本，核对下载的文件，然后启动 RemoteArc。",
    },
    command: {
      macos: {
        text: SHELL,
        note: {
          en: "For Apple silicon and Intel. No Node.js and no administrator password needed.",
          zh: "Apple 芯片和 Intel 都可以。不需要 Node.js，也不需要管理员密码。",
        },
      },
      windows: {
        text: "npx remotearc@latest",
        note: {
          en: "In PowerShell. Needs Node.js 20 or newer.",
          zh: "在 PowerShell 里运行，需要 Node.js 20 或更新版本。",
        },
      },
      linux: {
        text: SHELL,
        note: {
          en: "No Node.js and no sudo needed. Run inside WSL, it installs into WSL.",
          zh: "不需要 Node.js，也不需要 sudo。在 WSL 里运行，就装在 WSL 里。",
        },
      },
    },
  },
  {
    heading: { en: "Approve the computer", zh: "批准这台电脑" },
    text: {
      en: "The app does this for you. After a command, RemoteArc opens a page in your browser. If it does not, open the link the terminal shows.",
      zh: "用客户端的话，它已经替你批准好了。用命令安装时，RemoteArc 会在浏览器里打开一个页面。没有打开的话，点终端里显示的链接。",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "Sign in with the account your AI uses.",
          zh: "用你的 AI 所用的同一个账号登录。",
        },
        {
          en: "Check that the code on the page is the one in the terminal.",
          zh: "核对页面上的代码和终端里的一样。",
        },
        { en: "Approve it.", zh: "点批准。" },
      ],
    },
    note: {
      en: "The code lasts 10 minutes. If it has expired, run `remotelink` for a new one.",
      zh: "代码 10 分钟内有效。过期了，运行 `remotelink` 就有新的。",
    },
  },
  {
    heading: { en: "Choose what your AI may do", zh: "选择 AI 能做什么" },
    text: {
      en: "Once the computer is connected, the app or that page asks what AI may do on it, and in which folder. Everything starts on. Turn off what you do not want.",
      zh: "电脑连上以后，客户端或那个页面会问 AI 在这台电脑上能做什么、能在哪个文件夹里做。一开始全部打开，不想要的关掉就行。",
    },
    list: {
      items: [
        {
          en: "**Read access** lists folders, reads files and sees what is running. It is always on and changes nothing.",
          zh: "“读取权限”：列出文件夹、读文件、看正在运行的程序。始终开启，什么都不改。",
        },
        {
          en: "**File editing** creates and changes files in the folder you choose. [Undo](/docs/files) can take a change back.",
          zh: "“文件编辑”：在你选的文件夹里新建和修改文件。改动可以[撤销](/docs/files)。",
        },
        {
          en: "**Terminal access** runs commands, with the rights of your own user on that computer. Undo cannot take back what a command does.",
          zh: "“终端权限”：运行命令，权限和你在这台电脑上的用户一样。命令做的事不能撤销。",
        },
      ],
    },
    paragraphs: [
      {
        en: "You can change it at any time in the Dashboard: **Devices**, the computer, **AI access**. The guide [What your AI may do](/docs/devices) says what each level there turns on.",
        zh: "以后随时可以在 Dashboard 里改：“设备”、这台电脑、“AI 权限”。那里的每个级别会打开什么，见[AI 能做什么](/docs/devices)。",
      },
    ],
  },
  {
    heading: { en: "Try it", zh: "试一试" },
    text: {
      en: "Start a new chat in your AI and ask for something small. The first time, it may ask whether it may use RemoteArc.",
      zh: "在你的 AI 里新开一个对话，让它做一件小事。第一次它可能会问能不能使用 RemoteArc。",
    },
    prompt: FIRST_ASK,
  },
  {
    heading: { en: "Keep it online", zh: "让它保持在线" },
    text: {
      en: "RemoteArc keeps running after you close the app or the terminal, and comes back when you sign in to the computer. A computer that is off or asleep cannot be reached, and nobody can wake it from outside.",
      zh: "关掉客户端或终端以后，RemoteArc 继续运行；你登录电脑时，它会自己回来。关机或睡眠的电脑连不上，也没有办法从外面唤醒。",
    },
  },
  {
    heading: { en: "Update or remove it", zh: "更新或移除" },
    text: {
      en: "Both are in the Dashboard: **Devices**, the computer, **About**. An update takes under a minute and keeps your settings. After **Remove**, no AI can reach the computer.",
      zh: "都在 Dashboard 里：“设备”、这台电脑、“关于”。更新不到一分钟，设置都会保留。点“移除”以后，任何 AI 都连不上这台电脑。",
    },
    paragraphs: [
      {
        en: "On the computer itself, this stops RemoteArc and forgets the pairing:",
        zh: "在电脑上运行这一条，会停止 RemoteArc，并忘掉配对：",
      },
    ],
    after: { text: "remotelink --reset" },
  },
];
