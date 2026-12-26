import type { DocSection } from "../catalog.js";

/** /docs/install-app: the phone app first, then the web version in its own window. */
export const installAppSections: DocSection[] = [
  {
    heading: { en: "Get the iPhone and iPad app", zh: "安装 iPhone 和 iPad 应用" },
    text: {
      en: "The app is free. It looks after the computers you have connected, so [install RemoteArc on a computer](/docs/install) too.",
      zh: "应用免费。它管理的是你已经连接的电脑，所以也要[在电脑上安装 RemoteArc](/docs/install)。",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "[Get it from the App Store](/downloads#phone-app). It is there in every region except China mainland.",
          zh: "[在 App Store 下载](/downloads#phone-app)。除中国大陆外，所有地区都有。",
        },
        {
          en: "Sign in with the account your computers use. They appear under **Computers**.",
          zh: "用电脑所用的同一个账号登录，它们会出现在“电脑”里。",
        },
        {
          en: "Allow notifications, so that you hear when AI needs you.",
          zh: "允许通知，AI 需要你时你才会知道。",
        },
      ],
    },
    note: {
      en: "There is no Android app. On an Android phone, use the [web version](#use-the-web-version-in-its-own-window).",
      zh: "没有 Android 应用。Android 手机请用[网页版](#use-the-web-version-in-its-own-window)。",
    },
  },
  {
    heading: { en: "Answer when AI asks", zh: "AI 询问时作答" },
    text: {
      en: "When AI needs your approval, your phone gets a notification. Everything that waits for you is also at the top of **Overview**.",
      zh: "AI 需要你批准时，手机会收到通知。等你处理的事也都排在“概览”最上面。",
    },
    list: {
      items: [
        {
          en: "On Free, the notification says that something needs you. Open the app to see what it is and answer.",
          zh: "Free：通知只说有事等你处理。打开应用，看清是什么再回答。",
        },
        {
          en: "On Pro and Max, it also names the computer and what is waiting, and you can answer from the lock screen.",
          zh: "Pro 和 Max：通知还会写出是哪台电脑、在等什么，在锁屏上就能回答。",
        },
      ],
    },
  },
  {
    heading: { en: "What you can do from your phone", zh: "在手机上能做什么" },
    text: {
      en: "The app has four tabs. The rest, such as routines, Apps and settings, is in the menu.",
      zh: "应用有四个标签页。例程、应用和设置等其他功能在菜单里。",
    },
    list: {
      items: [
        {
          en: "**Overview** shows what waits for you and what happened last.",
          zh: "“概览”：等你处理的事和最近的动态。",
        },
        {
          en: "**Agents** starts a coding agent on one of your computers. Follow it, answer it and read its changes.",
          zh: "“Agent”：在你的一台电脑上启动编程 Agent，跟进它、回答它、查看它的改动。",
        },
        {
          en: "**Arc** takes a task in your own words and works on your computers and in your Apps.",
          zh: "“Arc”：用你自己的话交代一件事，它在你的电脑和应用里完成。",
        },
        {
          en: "**Computers** shows which ones are online. Open one to watch its screen, choose what AI may do there or undo a file change.",
          zh: "“电脑”：看哪些电脑在线。点开一台，可以看它的屏幕、选择 AI 能做什么，或撤销文件改动。",
        },
      ],
    },
  },
  {
    heading: { en: "Pause AI from your phone", zh: "在手机上暂停 AI" },
    text: {
      en: "To stop everything at once, open the menu, then **Settings**, then **AI access**. It pauses AI apps, routines, coding agents and the commands they left running.",
      zh: "要一次停下全部，打开菜单，点“设置”，再点“AI 访问”。AI 应用、例程、编程 Agent 和它们留在后台的命令都会暂停。",
    },
    paragraphs: [
      {
        en: "To pause one computer, open it under **Computers** and turn off **Allow AI clients**.",
        zh: "只暂停一台电脑：在“电脑”里点开它，关掉“允许 AI 使用这台电脑”。",
      },
    ],
  },
  {
    heading: { en: "Use the web version in its own window", zh: "让网页版有自己的窗口" },
    text: {
      en: "The Dashboard can open without the browser around it. It is the same site with the same account, on a computer or a phone.",
      zh: "Dashboard 可以在单独的窗口里打开，周围没有浏览器。网站和账号都不变，电脑和手机上都可以。",
    },
    list: {
      items: [
        {
          en: "**Chrome and Edge on a computer:** in the Dashboard, open **Settings**, then **Profile**, and choose **Install** beside **Web version**.",
          zh: "电脑上的 Chrome 和 Edge：在 Dashboard 里打开“设置”，再点“个人资料”，在“网页版”旁边点“安装”。",
        },
        {
          en: "**Safari on a Mac:** choose **File**, then **Add to Dock**.",
          zh: "Mac 上的 Safari：点“文件”，再点“添加到程序坞”。",
        },
        {
          en: "**iPhone and iPad:** in Safari, choose **Share**, then **Add to Home Screen**.",
          zh: "iPhone 和 iPad：在 Safari 里点“分享”，再点“添加到主屏幕”。",
        },
        {
          en: "**Android:** in Chrome, open the browser menu and choose to install the app or add it to the home screen.",
          zh: "Android：在 Chrome 里打开浏览器菜单，选择安装应用或添加到主屏幕。",
        },
      ],
    },
    note: {
      en: "Closing this window does not stop RemoteArc on your computers.",
      zh: "关掉这个窗口，不会停止你电脑上的 RemoteArc。",
    },
  },
];
