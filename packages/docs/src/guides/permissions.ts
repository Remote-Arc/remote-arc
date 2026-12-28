import type { DocCopy, DocSection } from "../catalog.js";

const copy = (en: string, zh: string): DocCopy => ({ en, zh });

/** /docs/devices: what an AI may do on one computer, who else may use it, and how to stop it. */
export const permissionsSections: DocSection[] = [
  {
    heading: copy("Choose a level", "选一个级别"),
    text: copy(
      "Each computer has its own level. Open **Devices** in the Dashboard, the computer, **AI access**. A change counts from the next request on, and your AI does not have to be reconnected.",
      "每台电脑各有自己的级别。在 Dashboard 里打开“设备”、这台电脑、“AI 权限”。改动从下一个请求开始生效，AI 不用重新连接。",
    ),
    list: {
      items: [
        copy(
          "**Read only**: list folders, read files and see what is running. Nothing changes.",
          "“只读”：列出文件夹、读文件、看正在运行的程序。什么都不改。",
        ),
        copy(
          "**Edit files**: also create and change files in the folders you trust.",
          "“可改文件”：还能在你信任的文件夹里新建和修改文件。",
        ),
        copy(
          "**Full access**: also run commands. They have the rights of your own user on that computer.",
          "“完全访问”：还能运行命令，权限和你在这台电脑上的用户一样。",
        ),
      ],
    },
    paragraphs: [
      copy(
        "On Pro and Max, **Edit files** and **Full access** also turn on **Desktop control**, the screen, mouse and keyboard, on a computer that offers it. To leave it off, turn its switch off after you choose the level. Once you have set Desktop control yourself, a level no longer changes it.",
        "在 Pro 和 Max 里，选“可改文件”或“完全访问”，还会一起打开“桌面控制”，也就是屏幕、鼠标和键盘（这台电脑支持的话）。不想要，选完级别以后关掉它的开关。你自己设置过“桌面控制”以后，换级别不会再改动它。",
      ),
      copy(
        "Under the levels, each skill has a switch of its own, for a mix that none of the three has.",
        "级别下面，每一项能力都有自己的开关，可以自由搭配。",
      ),
    ],
  },
  {
    heading: copy("Trust a folder", "信任一个文件夹"),
    text: copy(
      "An AI changes files and starts commands only in the folders you trust. Add them on the computer’s page under **Files**, **Add folder**. It can still read elsewhere, except what is protected.",
      "AI 只能在你信任的文件夹里修改文件和启动命令。在这台电脑的“文件”页点“添加文件夹”。别的地方它仍然可以读，受保护的除外。",
    ),
    note: copy(
      "With the terminal on, a command started in a trusted folder can reach other folders too. If that is too much, leave the terminal off.",
      "打开终端以后，在信任的文件夹里启动的命令也能碰到别的文件夹。不想这样，就不要打开终端。",
    ),
  },
  {
    heading: copy("Keep private files closed", "不让 AI 碰私密文件"),
    text: copy(
      "File tools cannot open passwords, keys and sign-in files. This is on from the start: **Files**, **Keep private files away from AI**.",
      "文件工具打不开密码、密钥和登录文件。这一项一开始就是打开的：“文件”、“不让 AI 碰私密文件”。",
    ),
    list: {
      items: [
        copy(
          "Add your own files and folders to it under **Also protected**.",
          "在“另外保护的”里，可以加上你自己的文件和文件夹。",
        ),
        copy(
          "Let one file through under **Exceptions**. The rest stays closed.",
          "在“例外”里，可以放行某一个文件，其他的仍然打不开。",
        ),
      ],
    },
  },
  {
    heading: copy("What has a switch of its own", "单独开关的几项"),
    text: copy(
      "These go further than files and commands. Each can be turned on or off by itself.",
      "这几项比文件和命令更进一步，每一项都可以单独打开或关闭。",
    ),
    list: {
      items: [
        copy(
          "**Browser**: one switch over two browsers. One is AI’s own, which **Browser tasks** run in; the other is your Chrome, through the RemoteArc extension. Press the row to turn on only one of them. See [Browser](/docs/browser).",
          "“浏览器”：一个开关管两个浏览器。一个是 AI 自己的，“浏览器任务”在里面运行；另一个是你的 Chrome，通过 RemoteArc 扩展使用。点这一行，可以只打开其中一个。见[浏览器](/docs/browser)。",
        ),
        copy(
          "**Desktop control**: the screen, mouse and keyboard, on Pro and Max. See [Screen, mouse and keyboard](/docs/computer-use).",
          "“桌面控制”：屏幕、鼠标和键盘，包含在 Pro 和 Max 里。见[屏幕、鼠标和键盘](/docs/computer-use)。",
        ),
        copy(
          "**Shut down and restart**: off from the start. Until you turn it on, such commands are refused.",
          "“关机和重启”：一开始是关的。你打开之前，这类命令都会被拒绝。",
        ),
      ],
    },
  },
  {
    heading: copy("Answer a request", "回应 AI 的请求"),
    text: copy(
      "When an AI wants to change a file outside your trusted folders, or is about to pay, send, publish or delete something on a website, RemoteArc asks you first. The request waits in the Dashboard under **Security**, **Waiting for you**.",
      "AI 想修改信任文件夹以外的文件，或者要在网站上付款、发送、发布、删除时，RemoteArc 会先问你。请求在 Dashboard 的“安全”页，“等你处理”里。",
    ),
    list: {
      items: [
        copy(
          "Allow it once, for 10 minutes or always, or say no. Which of these you can choose depends on the request.",
          "可以只允许一次、允许 10 分钟、始终允许，或者拒绝。能选哪几种，要看是什么请求。",
        ),
        copy(
          "What you always allow is listed on the same page, and you can take it back there.",
          "你始终允许的，都列在同一页，随时可以收回。",
        ),
        copy(
          "A request that nobody answers runs out. If the AI still needs it, it asks again.",
          "没有人回应的请求会过期。AI 还需要的话，会再问一次。",
        ),
      ],
    },
  },
  {
    heading: copy("Share a computer", "共享一台电脑"),
    text: copy(
      "Someone else’s AI can use your computer with the access you choose: view only, edit files, or edit and run commands. Open the menu of the computer, choose **Share…** and enter the email address of their RemoteArc account.",
      "别人的 AI 也可以用你的电脑，权限由你选：只能看、可以改文件，或者还能运行命令。打开这台电脑的菜单，选“共享…”，输入对方 RemoteArc 账号的邮箱。",
    ),
    list: {
      items: [
        copy(
          "They cannot use desktop control, browser tasks, background commands or file transfers, and cannot change the settings of the computer.",
          "对方不能用桌面控制、浏览器任务、后台命令和文件传输，也不能改这台电脑的设置。",
        ),
        copy(
          "Their calls on it count toward your allowance.",
          "对方在这台电脑上的调用，算在你的额度里。",
        ),
        copy("Stop sharing in the same place at any time.", "随时可以在同一个地方停止共享。"),
      ],
    },
  },
  {
    heading: copy("Stop everything", "全部停下来"),
    text: copy(
      "**Security**, **Pause all AI** stops what is running on all your computers and lets nothing new start until you press **Resume AI**. For one computer, use **Pause** on its **Background** page.",
      "“安全”页的“暂停所有 AI”会停掉所有电脑上正在运行的工作，在你点“恢复 AI”之前，什么都不会再启动。只停一台电脑，用它“后台”页上的“暂停”。",
    ),
    paragraphs: [
      copy(
        "To make a computer read-only from its own side, start RemoteArc on it like this. The Dashboard cannot raise it then.",
        "想从电脑这一边限定为只读，就这样启动 RemoteArc。这时 Dashboard 也放不开。",
      ),
    ],
    after: { text: "remotelink --safe" },
  },
];
