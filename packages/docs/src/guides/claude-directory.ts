import type { DocTopic } from "../catalog.js";

/**
 * RemoteArc's two addresses for Claude: the one made for Claude's connector
 * directory, and the full one people add by hand. Opens at its address, in no
 * menu, search or sitemap, until the directory lists it (catalog.ts).
 */
export const claudeDirectoryTopic: DocTopic = {
  slug: "claude-directory",
  group: "start",
  title: {
    en: "Two versions of RemoteArc for Claude",
    zh: "Claude 可用的两个 RemoteArc 版本",
  },
  description: {
    en: "What the version made for Claude's connector directory can do, what it leaves out, and how to add the full version.",
    zh: "为 Claude 连接器目录准备的版本能做什么、不包含什么，以及怎样添加完整版。",
  },
  sections: [
    {
      heading: { en: "Which version is which", zh: "两个版本分别是什么" },
      text: {
        en: "Both versions use the same RemoteArc account, the same computers and the permissions you set for each computer. They differ in what Claude can do.",
        zh: "两个版本使用同一个 RemoteArc 账号和同样的电脑，也都遵守你为每台电脑设置的权限。区别在于 Claude 能做什么。",
      },
      list: {
        items: [
          {
            en: "Directory version, https://mcp.remotearc.app/claude: files, commands, running programs, several computers at once and routines.",
            zh: "目录版，地址是 https://mcp.remotearc.app/claude：文件、命令、正在运行的程序、同时操作多台电脑，以及例程。",
          },
          {
            en: "Full version, https://mcp.remotearc.app/mcp: all of that, and also websites, the computer's screen and the Apps you connect, such as GitHub and Slack.",
            zh: "完整版，地址是 https://mcp.remotearc.app/mcp：以上全部，另外还能操作网页、电脑屏幕，以及你连接的应用，例如 GitHub 和 Slack。",
          },
        ],
      },
    },
    {
      heading: { en: "What the directory version does", zh: "目录版能做什么" },
      text: {
        en: "It changes real things on your computers, so it helps to know what each part can do.",
        zh: "它会真正改动你的电脑，所以最好先了解每一部分能做什么。",
      },
      list: {
        items: [
          {
            en: "Files: lists folders, reads files, writes and edits text files, and copies files between your computers. It can overwrite a file.",
            zh: "文件：列出文件夹、读取文件、写入和编辑文本文件，也能在你的电脑之间复制文件。它可以覆盖已有文件。",
          },
          {
            en: "Commands: runs terminal commands and background programs as you. A command can do what you can do in a terminal, including installing software and deleting files.",
            zh: "命令：以你的身份运行终端命令和后台程序。你在终端里能做的，命令都能做，包括安装软件和删除文件。",
          },
          {
            en: "Several computers: runs the same command on up to 25 of your computers at once.",
            zh: "多台电脑：在你最多 25 台电脑上同时运行同一条命令。",
          },
          {
            en: "Routines: saves commands that run on a schedule or when something calls their address, also after the chat ends.",
            zh: "例程：保存一组命令，按时间运行，或在有人调用它的地址时运行，对话结束后也会继续。",
          },
        ],
      },
    },
    {
      heading: { en: "What the directory version leaves out", zh: "目录版不包含什么" },
      text: {
        en: "It does not act in a browser where you are signed in, take a password from you or connect to your accounts at other services.",
        zh: "它不会在你已经登录的浏览器里操作，不会向你收集密码，也不会连接你在其他服务上的账号。",
      },
      list: {
        items: [
          {
            en: "Websites and the screen: opening, reading, clicking or filling in pages, in a RemoteArc window or in your own Chrome, and looking at a computer's screen or using its mouse and keyboard.",
            zh: "网页和屏幕：在 RemoteArc 窗口或你自己的 Chrome 里打开、阅读、点击或填写网页，以及查看电脑屏幕、使用它的鼠标和键盘。",
          },
          {
            en: "Passwords: asking you for a password or key and giving it to a command.",
            zh: "密码：向你索取密码或密钥，再交给命令使用。",
          },
          {
            en: "Apps and other services: reading or changing anything in GitHub, Slack, Gmail and the other accounts you connect, copying a GitHub repository to a computer in one step, and routines that send a message or check a web page.",
            zh: "应用和其他服务：读取或修改 GitHub、Slack、Gmail 等你连接的账号里的内容，一步把 GitHub 仓库复制到电脑上，以及发消息、检查网页的例程。",
          },
          {
            en: "Work an AI goes on with by itself after the chat ends: goals, repairing a routine that failed, and the list of your coding agents' sessions.",
            zh: "对话结束后由 AI 自己接着做的事：目标、修复失败的例程，以及你的编程助手会话列表。",
          },
        ],
      },
      note: {
        en: "Routines and goals you made elsewhere go on as before. Claude is told how many there are, and you manage them in the Dashboard.",
        zh: "你在别处建的例程和目标照常运行。Claude 会知道有几个，你在 Dashboard 里管理它们。",
      },
    },
    {
      heading: { en: "What you decide", zh: "由你决定的事" },
      text: {
        en: "These rules are the same in both versions.",
        zh: "两个版本的规则相同。",
      },
      list: {
        items: [
          {
            en: "A newly paired computer is read only. The step after pairing offers file editing and commands, already switched on and limited to one folder. They start only when you press Continue, and you can turn either off there or later.",
            zh: "新配对的电脑只能读取。配对后的那一步会提供文件编辑和命令，默认已勾选，并限定在一个文件夹内。你按下“继续”后才会生效，当时或以后都可以关掉其中任何一项。",
          },
          {
            en: "Saving a file outside the folders you trust waits for your approval. A command has to start in a trusted folder, but it can still reach other files on the computer.",
            zh: "在你信任的文件夹以外保存文件，要等你批准。命令必须从信任的文件夹开始运行，但它仍然可以访问电脑上的其他文件。",
          },
          {
            en: "A command does not wait for you in RemoteArc. Claude may ask you first, depending on your settings in Claude.",
            zh: "命令不会在 RemoteArc 里等你批准。Claude 可能会先问你，取决于你在 Claude 里的设置。",
          },
          {
            en: "You can undo a file that Claude wrote or edited with the file tools. Do not count on undo for what a command changes, sends or deletes.",
            zh: "Claude 用文件工具写入或编辑的文件可以撤销。命令改动、发送或删除的内容，不要指望能撤销。",
          },
          {
            en: "You can pause all AI, or disconnect Claude or a computer, at any time in the Dashboard.",
            zh: "你可以随时在 Dashboard 暂停所有 AI，或断开 Claude 或某台电脑。",
          },
        ],
      },
    },
    {
      heading: { en: "Add the full version", zh: "添加完整版" },
      text: {
        en: "You add the full version yourself, as a custom connector.",
        zh: "完整版需要你自己添加，方式是自定义连接器。",
      },
      list: {
        ordered: true,
        items: [
          {
            en: "In Claude, open Customize → Connectors and add a custom connector. On a Team or Enterprise plan, an owner adds it first in Organization settings.",
            zh: "在 Claude 里打开 Customize → Connectors，添加自定义连接器。Team 或 Enterprise 套餐要先由所有者在 Organization settings 里添加。",
          },
          {
            en: "Name it RemoteArc and paste https://mcp.remotearc.app/mcp as its address.",
            zh: "名称填 RemoteArc，地址粘贴 https://mcp.remotearc.app/mcp。",
          },
          {
            en: "Press Connect, sign in to RemoteArc and allow access.",
            zh: "点击 Connect，登录 RemoteArc 并允许访问。",
          },
        ],
      },
      paragraphs: [
        {
          en: "The two are separate connections, each with its own name and its own choice of computers under AI connections in the Dashboard. Allowing one gives nothing to the other. Most people need only one: with both on, Claude sees the same file and command tools twice.",
          zh: "两个版本是两个独立的连接，在 Dashboard 的“AI 连接”里各有自己的名称和电脑范围。允许其中一个，不会给另一个任何权限。大多数人只需要一个：两个都打开时，Claude 会看到两套相同的文件和命令工具。",
        },
      ],
    },
  ],
  links: [
    ["/install/claude", "Set up Claude", "设置 Claude"],
    ["/docs/devices", "Devices and permissions", "设备与权限"],
    ["/docs/apps", "App connections", "应用连接"],
    ["/security-model", "Security model", "安全模型"],
  ],
};
