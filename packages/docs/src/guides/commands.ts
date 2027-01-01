import type { DocCopy, DocSection } from "../catalog.js";

const copy = (en: string, zh: string): DocCopy => ({ en, zh });

/** /docs/processes: commands an AI runs on a computer, short and long. */
export const commandsSections: DocSection[] = [
  {
    heading: copy("Let your AI run a command", "让 AI 运行命令"),
    text: copy(
      "Choose **Full access** for the computer, or turn on **Terminal** under **AI access**. Then say what you want done. You do not have to know the command.",
      "给这台电脑选“完全访问”，或者在“AI 权限”里打开“终端”。然后说你要做什么，不需要知道命令怎么写。",
    ),
    prompt: copy(
      "Run the tests of my shop project on the desktop computer and explain what fails.",
      "在我的台式机上运行 shop 项目的测试，告诉我哪里没通过、为什么。",
    ),
    note: copy(
      "Commands run as your own user on that computer. They start in a folder you trust, but they are not locked into it.",
      "命令以你在这台电脑上的用户身份运行。它们从你信任的文件夹开始，但并不会被关在里面。",
    ),
  },
  {
    heading: copy("Commands that take long", "要花很长时间的命令"),
    text: copy(
      "A command can answer directly for up to two minutes. Anything longer, such as a build or an export, runs in the background. Your AI can look at it later and tell you how it went.",
      "直接等结果的命令最多两分钟。更久的，例如构建或导出，会在后台运行。AI 之后可以去看，再告诉你结果。",
    ),
    list: {
      items: [
        copy(
          "It goes on when you close the chat. It ends when the computer is turned off.",
          "关掉对话，它会继续运行。电脑关机，它就结束了。",
        ),
        copy(
          "See or stop it yourself: **Devices**, the computer, **Background**, **Programs AI started**.",
          "自己查看或停掉：“设备”、这台电脑、“后台”、“AI 启动的程序”。",
        ),
        copy(
          "On Free one can run at a time, over all your computers. [Pro and Max](/pricing) have no such limit.",
          "Free 套餐同时只能运行一条，所有电脑合起来算。[Pro 和 Max](/pricing) 没有这个限制。",
        ),
      ],
    },
  },
  {
    heading: copy("Commands that come back", "定时重复的命令"),
    text: copy(
      "To run something every morning, or after a push to GitHub, ask for a routine instead. It is saved, waits while the computer is off, and keeps the result of each run. See [Tasks and routines](/docs/tasks).",
      "想每天早上运行，或者 GitHub 有推送以后运行，就让 AI 建一个例程。它会保存下来，电脑关机时会等着，每次运行的结果也都留着。见[任务与例程](/docs/tasks)。",
    ),
    paragraphs: [
      copy(
        "A server that must always run belongs to the system itself: launchd on a Mac, systemd on Linux, a service on Windows.",
        "必须一直开着的服务，应该交给系统管理：Mac 用 launchd，Linux 用 systemd，Windows 用服务。",
      ),
    ],
  },
  {
    heading: copy("What RemoteArc refuses", "RemoteArc 会拒绝什么"),
    text: copy(
      "Before a command runs, Safety Guard checks where it would delete. It refuses to delete a whole drive, your home folder and your personal folders, system folders, and any place it cannot tell for sure. Commands known to wipe a disk are refused too.",
      "命令运行之前，Safety Guard 会检查它要删除哪里。整个磁盘、你的主文件夹和个人文件夹、系统文件夹，以及它无法确定的位置，都会拒绝删除。已知会清空磁盘的命令也会拒绝。",
    ),
    note: copy(
      "This prevents accidents. It is not a sandbox: a command can still reach what your user can reach. For more distance, use a separate user account or a separate computer.",
      "这是为了防止意外，不是沙箱：你的用户能碰到的，命令也能碰到。想隔得更开，就用一个单独的用户账号或单独的电脑。",
    ),
  },
];
