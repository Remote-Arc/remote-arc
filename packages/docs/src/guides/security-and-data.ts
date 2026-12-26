import type { DocCopy, DocSection } from "../catalog.js";

const copy = (en: string, zh: string): DocCopy => ({ en, zh });

/** /docs/security: who can reach what, what passes through us, and how to close the door. */
export const securitySections: DocSection[] = [
  {
    heading: copy("Who can reach your computer", "谁能连上你的电脑"),
    text: copy(
      "Only the AIs you have allowed yourself, and the AI of people you share the computer with. The computer connects out to RemoteArc. No port is opened on it or on your router.",
      "只有你自己允许过的 AI，以及你共享了电脑的那些人的 AI。电脑是主动连到 RemoteArc 的，电脑和路由器上都不用打开端口。",
    ),
    paragraphs: [
      copy(
        "Each request is checked twice: by RemoteArc for the account and the AI, and by the program on the computer for [what you allow there](/docs/devices).",
        "每个请求检查两次：RemoteArc 检查账号和 AI，电脑上的程序检查[你在这台电脑上允许了什么](/docs/devices)。",
      ),
    ],
  },
  {
    heading: copy("What passes through RemoteArc", "哪些内容会经过 RemoteArc"),
    text: copy(
      "What an AI reads, writes and runs goes through our servers to the AI you use. It is encrypted on the way, but this is not end-to-end encryption: our servers handle it while they pass it on.",
      "AI 读取、写入和运行的内容，会经过我们的服务器送到你用的 AI。传输过程是加密的，但不是端到端加密：我们的服务器在转送时会处理这些内容。",
    ),
    list: {
      items: [
        copy(
          "We note which tool was used, on which computer, when, and whether it worked. We do not log what was in it.",
          "我们会记下用了哪个工具、在哪台电脑、什么时候、有没有成功，不记录里面的内容。",
        ),
        copy(
          "A saved task or routine keeps its commands and what each run found, so that you can read it later.",
          "保存的任务和例程会留下它的命令和每次运行的结果，方便你以后查看。",
        ),
        copy(
          "Arc keeps your conversations, encrypted, until you delete them. Answers written from your Google data go after 7 days.",
          "Arc 会加密保存你的对话，直到你删除。用到你的 Google 数据写的回答，7 天后清掉。",
        ),
        copy(
          "Copies for Undo and deleted files stay on your computer.",
          "用来撤销的副本和删掉的文件只留在你的电脑上。",
        ),
      ],
    },
    note: copy(
      "[The privacy page](/privacy) lists everything we keep, and for how long.",
      "[隐私页](/privacy)列出了我们保存的所有内容和保存多久。",
    ),
  },
  {
    heading: copy("Passwords and keys", "密码和密钥"),
    text: copy(
      "Never type a password into a chat. When an AI needs one, RemoteArc gives you a page to enter it. It goes to your computer encrypted from end to end, and the AI does not see it.",
      "不要把密码打进对话里。AI 需要密码时，RemoteArc 会给你一个页面来输入。它端到端加密送到你的电脑，AI 看不到。",
    ),
    paragraphs: [
      copy(
        "You can let the computer remember it. **Security**, **Remembered secrets** lists what is remembered and forgets it.",
        "你可以让电脑记住它。“安全”页的“记住的密钥”里能看到记住了哪些，也能忘掉。",
      ),
    ],
  },
  {
    heading: copy("Not a sandbox", "这不是沙箱"),
    text: copy(
      "Levels, trusted folders and Safety Guard keep an AI from doing what you did not allow, and prevent accidents. They do not lock commands away from the rest of your computer: with the terminal on, a command can do what your own user can do.",
      "级别、信任的文件夹和 Safety Guard 能挡住你没有允许的事，也能防止意外。但它们不会把命令和电脑的其他部分隔开：打开终端以后，你的用户能做的，命令也能做。",
    ),
    list: {
      items: [
        copy("For work with files alone, leave the terminal off.", "只处理文件，就不要打开终端。"),
        copy(
          "For work you do not trust, use a separate user account, a virtual machine or a separate computer.",
          "不放心的工作，放到单独的用户账号、虚拟机或单独的电脑上做。",
        ),
      ],
    },
  },
  {
    heading: copy("Protect your account", "保护你的账号"),
    text: copy(
      "Whoever can sign in to your account can reach your computers.",
      "能登录你账号的人，就能连上你的电脑。",
    ),
    list: {
      items: [
        copy(
          "Turn on **Two-step sign-in** in **Settings**, **Security**, and keep the recovery codes somewhere safe.",
          "在“设置”的“安全”里打开“两步登录”，把恢复码存在安全的地方。",
        ),
        copy(
          "A sign-in you do not know: press **Sign out everywhere else** there, then secure the email you sign in with.",
          "看到不认识的登录，在那里点“退出其他所有登录”，再检查你用来登录的邮箱。",
        ),
        copy(
          "**Pause all AI** on the **Security** page stops everything at once.",
          "“安全”页的“暂停所有 AI”可以马上让一切停下来。",
        ),
      ],
    },
  },
  {
    heading: copy("Take access away", "收回访问权限"),
    text: copy("Each of these can go without the others.", "这几样可以分别收回。"),
    list: {
      items: [
        copy("An AI: disconnect it under **AI connections**.", "某个 AI：在“AI 连接”里断开。"),
        copy(
          "A computer: **Devices**, the computer, **About**, **Remove**.",
          "某台电脑：“设备”、这台电脑、“关于”、“移除”。",
        ),
        copy(
          "An App: open it under **Apps** and disconnect the account.",
          "某个应用：在“应用”里打开它，断开账号。",
        ),
      ],
    },
  },
];
