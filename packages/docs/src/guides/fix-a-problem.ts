import type { DocCopy, DocSection } from "../catalog.js";

const copy = (en: string, zh: string): DocCopy => ({ en, zh });

/**
 * What stops people most, first things first: the usage review counts how many people met
 * each one in a week. `says` is what the AI reads, so a search for the message leads here.
 */
export const commonProblems: DocSection[] = [
  {
    heading: copy("The computer is offline", "电脑离线"),
    says: "device offline",
    text: copy(
      "RemoteArc reaches a computer only while it is on, awake and connected to the internet, with RemoteArc running on it. It cannot be woken from outside.",
      "电脑开着、没有睡眠、连着网，并且 RemoteArc 正在运行，才能连上。没有办法从外面唤醒它。",
    ),
    list: {
      ordered: true,
      items: [
        copy(
          "Wake the computer and sign in to it. On a Mac and on Windows, RemoteArc starts when you sign in.",
          "唤醒电脑并登录。在 Mac 和 Windows 上，你登录以后 RemoteArc 才会启动。",
        ),
        copy("Check that it has internet.", "看看它有没有连上网。"),
        copy(
          "If it stays offline for a minute, start RemoteArc there: open the app, or run `remotelink` in a terminal.",
          "一分钟后还是离线，就在那台电脑上启动 RemoteArc：打开应用，或在终端里运行 `remotelink`。",
        ),
        copy(
          "In the Dashboard, open **Devices**, the computer, **Background**. **Stay connected in the background** should be on. If **Repair** shows there, press it.",
          "在 Dashboard 里打开“设备”、这台电脑、“后台”。“在后台保持连接”应该是打开的。如果那里有“修复”，点一下。",
        ),
      ],
    },
    note: copy(
      "A saved task waits, and goes on when the computer is back.",
      "保存的任务会等着，电脑回来以后继续。",
    ),
  },
  {
    heading: copy("A path does not exist", "路径不存在"),
    says: "PATH_NOT_FOUND",
    text: copy(
      "The file or folder is not on this computer under that name. Most often the AI guessed it.",
      "这台电脑上没有这个名字的文件或文件夹。多半是 AI 猜的。",
    ),
    list: {
      ordered: true,
      items: [
        copy(
          "If you have more than one computer, say which one you mean, by its name in RemoteArc.",
          "如果你有几台电脑，说清楚是哪一台，用它在 RemoteArc 里的名字。",
        ),
        copy(
          "Ask your AI to list the nearest folder that exists. Since version 0.9.8, RemoteArc tells it which one that is and which names there are similar.",
          "让 AI 列出最近的、存在的那个文件夹。从 0.9.8 版起，RemoteArc 会告诉它是哪一个，以及里面哪些名字相近。",
        ),
        copy(
          "Or give it the full path. On a Mac, select the file in Finder and press Option-Command-C. On Windows, hold Shift, right-click the file and choose Copy as path.",
          "或者直接给它完整路径。在 Mac 的访达里选中文件，按 Option-Command-C。在 Windows 上按住 Shift，右键点文件，选“复制文件地址”（Windows 10 上叫“复制为路径”）。",
        ),
      ],
    },
  },
  {
    heading: copy("The computer does not answer", "电脑没有回应"),
    says: "No answer came back from the computer in time.",
    text: copy(
      "The request was sent, and nothing came back in time. The computer may be busy or on a slow network. What you asked for may have happened all the same.",
      "请求已经发出去了，但没有按时收到回应。电脑可能正忙，或者网络很慢。你要做的事也可能已经做成了。",
    ),
    list: {
      ordered: true,
      items: [
        copy(
          "Check first whether it happened: look at the file yourself, or ask your AI to look.",
          "先确认有没有做成：自己看一眼文件，或让 AI 去看。",
        ),
        copy("Ask again only if it did not.", "确定没有做成，再让它重做。"),
        copy(
          "Ask your AI to run anything that takes longer than two minutes, such as a build, in the background.",
          "超过两分钟的事，例如构建，让 AI 放到后台运行。",
        ),
        copy(
          "If every request ends like this, restart RemoteArc on the computer, or the computer itself.",
          "如果每次都这样，重新启动那台电脑上的 RemoteArc，或者重启电脑。",
        ),
      ],
    },
  },
  {
    heading: copy("A tool is not turned on", "工具没有打开"),
    says: "is disabled for this device",
    text: copy(
      "You choose for each computer what an AI may do there. What you have not turned on, no AI can use.",
      "AI 在每台电脑上能做什么，由你决定。你没有打开的，任何 AI 都用不了。",
    ),
    list: {
      ordered: true,
      items: [
        copy(
          "In the Dashboard, open **Devices**, the computer, **AI access**.",
          "在 Dashboard 里打开“设备”、这台电脑、“AI 权限”。",
        ),
        copy(
          "Choose **Edit files** or **Full access**, or turn on only what is missing: **Terminal**, **Browser** or **Desktop control**. Press **Browser** to choose between Browser tasks and your Chrome. Desktop control comes with Pro and Max.",
          "选“可改文件”或“完全访问”，或者只打开缺的那一项：“终端”、“浏览器”或“桌面控制”。点“浏览器”，可以分别打开浏览器任务和你的 Chrome。桌面控制包含在 Pro 和 Max 里。",
        ),
        copy(
          "Ask your AI again. It does not have to be reconnected.",
          "让 AI 再试一次。不用重新连接。",
        ),
      ],
    },
    note: copy(
      "A computer where RemoteArc was started with `--safe` stays read-only, whatever the Dashboard says. Start it without that.",
      "如果启动 RemoteArc 时加了 `--safe`，这台电脑会一直是只读的，Dashboard 也改不了。启动时去掉它。",
    ),
  },
  {
    heading: copy("Too many background commands", "后台命令太多"),
    says: "BACKGROUND_TASK_LIMIT",
    text: copy(
      "On Free, one command at a time can run in the background, counted over all your computers. [Pro and Max](/pricing) have no such limit.",
      "Free 套餐同时只能有一条命令在后台运行，所有电脑合起来算。[Pro 和 Max](/pricing) 没有这个限制。",
    ),
    list: {
      items: [
        copy(
          "Wait until the running one ends, or ask your AI to stop it.",
          "等正在运行的那条结束，或让 AI 停掉它。",
        ),
        copy(
          "Or stop it yourself: **Devices**, the computer, **About**, **Programs AI started**.",
          "也可以自己停掉：“设备”、这台电脑、“关于”、“AI 启动的程序”。",
        ),
        copy(
          "A command that takes less than two minutes needs no background. Ask your AI to run it directly.",
          "两分钟以内的命令不需要放到后台。让 AI 直接运行。",
        ),
      ],
    },
  },
  {
    heading: copy("Your AI finds no computer", "AI 找不到电脑"),
    says: "No Windows, macOS, or Linux computer Agent is paired with this RemoteArc account yet.",
    text: copy(
      "No computer is connected yet, or your AI and the computer use two different accounts.",
      "还没有连接电脑，或者 AI 和电脑用的不是同一个账号。",
    ),
    list: {
      ordered: true,
      items: [
        copy(
          "Open **Devices** in the Dashboard. If the computer is not there, [install RemoteArc on it](/docs/install).",
          "在 Dashboard 里打开“设备”。如果电脑不在那里，[先在电脑上装好 RemoteArc](/docs/install)。",
        ),
        copy(
          "If it is there, your AI is signed in with another account. In the connector settings of your AI, remove RemoteArc, add it again and sign in with the account you use in the Dashboard.",
          "如果电脑在那里，说明 AI 登录的是另一个账号。在 AI 的连接器设置里移除 RemoteArc，重新添加，用你在 Dashboard 里用的账号登录。",
        ),
      ],
    },
  },
];

/** /docs/troubleshooting: those, and what else can stand in the way of a first answer. */
export const fixAProblemSections: DocSection[] = [
  ...commonProblems,
  {
    heading: copy("Your AI has to sign in again", "AI 需要重新登录"),
    says: "Authentication required.",
    text: copy(
      "The connection was made without signing in, or before a new feature existed, so RemoteArc may not do this for it.",
      "连接时没有登录，或者连接之后才有了新功能，所以 RemoteArc 还不能替它做这件事。",
    ),
    list: {
      items: [
        copy(
          "In the connector settings of your AI, disconnect RemoteArc, connect it again and approve what it asks for. Your computers and settings stay as they are.",
          "在 AI 的连接器设置里断开 RemoteArc，重新连接，并同意它请求的权限。你的电脑和设置都不会变。",
        ),
        copy(
          "Claude may say that RemoteArc is set up as not requiring sign-in. A connector that was added without a sign-in keeps failing. Open Plugins → RemoteArc, choose …, then Remove and Delete, and add it again with [the guide for Claude](/install/claude).",
          "Claude 可能会说 RemoteArc 被设成了不需要登录。没有登录就添加的连接器会一直用不了。打开 Plugins → RemoteArc，点「…」，选 Remove，再选 Delete，然后按[Claude 指南](/install/claude)重新添加。",
        ),
      ],
    },
  },
  {
    heading: copy("The pairing code is not accepted", "配对码用不了"),
    says: "We could not find this pairing code, or it has expired.",
    text: copy("A code lasts 10 minutes.", "配对码 10 分钟内有效。"),
    list: {
      items: [
        copy(
          "Start RemoteArc on the computer again for a new code: open the app, or run `remotelink`.",
          "在电脑上重新启动 RemoteArc，就有新的配对码：打开应用，或运行 `remotelink`。",
        ),
        copy(
          "If it says that the account has reached its limit of computers, remove one you no longer use: **Devices**, the computer, **About**, **Remove**. Or choose [a bigger plan](/pricing).",
          "如果提示账号的电脑数量已到上限，移除一台不用的：“设备”、这台电脑、“关于”、“移除”。或者换[更大的套餐](/pricing)。",
        ),
      ],
    },
  },
  {
    heading: copy("Claude asks you to be careful", "Claude 提醒你小心"),
    text: copy(
      "Claude does this before every question that a link has typed in for you, such as Try it in Claude on our pages. Read the question, then send it.",
      "凡是链接替你填好的问题，例如我们页面上的“去 Claude 试一句”，Claude 都会这样提醒。看一遍，再发送。",
    ),
  },
  {
    heading: copy("A routine has stopped", "例程停了"),
    text: copy(
      "A routine that failed, or whose result is not certain, waits for you instead of doing the same thing twice. **Routines** lists it first and says why, with one button that settles it. [More about routines](/docs/tasks).",
      "例程失败了，或者结果不确定，会停下来等你，不会把同一件事做两遍。“例程”页会把它排在最前，写明原因，并有一个按钮来处理。[更多关于例程](/docs/tasks)。",
    ),
  },
];
