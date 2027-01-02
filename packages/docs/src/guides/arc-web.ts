import type { DocTopic } from "../catalog.js";

/**
 * The ways Arc uses the web, what each can do and what it needs. Only what is open to
 * everyone stands here: a new way gets its row in the first table, and its own section,
 * on the day it opens. Switches are named as a computer's settings name them.
 */
export const arcWebTopic: DocTopic = {
  slug: "arc-web",
  group: "understand",
  title: { en: "How Arc uses the web", zh: "Arc 怎么上网" },
  description: {
    en: "What Arc reads without a computer, and when it uses the browser on yours.",
    zh: "哪些网页 Arc 不用电脑就能看，什么时候要用你电脑上的浏览器。",
  },
  sections: [
    {
      heading: { en: "Two ways to use the web", zh: "两种方式" },
      text: {
        en: "Arc reads public web pages by itself, with no computer. To click, fill in a form or use a site you’re signed in to, it works in a browser on your computer. You don’t have to choose: say what you need, and Arc takes the way that fits.",
        zh: "公开的网页，Arc 自己就能看，不用电脑。要点按钮、填表，或者用你登录过的网站，它就到你电脑上的浏览器里做。你不用选，说清楚要办什么，Arc 会用合适的那一种。",
      },
      table: {
        head: [
          { en: "What you want", zh: "你想做什么" },
          { en: "What Arc uses", zh: "Arc 用什么" },
        ],
        rows: [
          [
            { en: "Look something up, with sources", zh: "查一件事，要有来源" },
            { en: "Web search. No computer needed.", zh: "联网搜索。不用电脑。" },
          ],
          [
            { en: "Read a page, or compare a few", zh: "看一个网页，或者比较几个" },
            {
              en: "It opens the pages and reads them. No computer needed.",
              zh: "它自己打开网页来看。不用电脑。",
            },
          ],
          [
            { en: "Watch a page, such as a price", zh: "盯着一个网页，比如价格" },
            {
              en: "A routine that checks the page every few hours. No computer needed.",
              zh: "一个每隔几小时看一次的例程。不用电脑。",
            },
          ],
          [
            { en: "Click through a site or fill in a form", zh: "在网站上点按钮、填表" },
            {
              en: "AI’s own browser on your computer. The computer has to be on.",
              zh: "你电脑上“AI 自己的浏览器”。电脑要开着。",
            },
          ],
          [
            { en: "Use a site you’re already signed in to", zh: "用你已经登录的网站" },
            {
              en: "Your own Chrome, with the RemoteArc extension. The computer has to be on.",
              zh: "你自己的 Chrome，装上 RemoteArc 扩展。电脑要开着。",
            },
          ],
        ],
      },
    },
    {
      heading: { en: "Read pages without a computer", zh: "不用电脑看网页" },
      text: {
        en: "Give Arc an address, or ask a question that needs one. It opens the page, reads the text and can go on to the links in it. This works on your phone too, with your computers off. There is nothing to set up.",
        zh: "给 Arc 一个网址，或者问一件要看网页才知道的事。它会打开网页，读上面的文字，也能接着看里面的链接。在手机上也行，电脑关着也行，不用设置。",
      },
      prompt: {
        en: "Open these two pages and tell me which one is cheaper, with delivery: ",
        zh: "打开这两个网页，告诉我连运费算在内哪个便宜：",
      },
      list: {
        items: [
          {
            en: "It only reads. It doesn’t sign in, press buttons, fill in forms or pay.",
            zh: "它只看。不登录，不点按钮，不填表，也不付款。",
          },
          {
            en: "Some sites don’t let it in, or show their results only to people. Flight prices are like that. Arc tells you when it couldn’t read a page, and doesn’t guess.",
            zh: "有的网站不让它进，或者结果只给真人看，机票价格就是这样。看不到的时候 Arc 会直接告诉你，不会猜。",
          },
          {
            en: "Once Arc has read a page, an email or a file, it asks you before it opens an address that didn’t come from you, from a search or from that page.",
            zh: "Arc 读过网页、邮件或文件之后，如果要打开的网址不是你给的、不是搜到的，也不在那个网页上，会先问你。",
          },
          {
            en: "A page it reads uses a little of your Arc usage. A page it couldn’t read uses none.",
            zh: "看成一个网页，用掉你一点点 Arc 用量。没看成的不算。",
          },
        ],
      },
    },
    {
      heading: { en: "Use the browser on your computer", zh: "用你电脑上的浏览器" },
      text: {
        en: "For anything more than reading, Arc works on a computer you’ve connected. RemoteArc has to be running there.",
        zh: "要做的不只是看，Arc 就到你连接的电脑上做。那台电脑上的 RemoteArc 要开着。",
      },
      list: {
        ordered: true,
        items: [
          {
            en: "In the Dashboard, open **Devices**, choose the computer, then **AI access**, and turn on **Browser**.",
            zh: "在 Dashboard 打开“设备”，选这台电脑，再打开“AI 权限”，把“浏览器”打开。",
          },
          {
            en: "Press that row to see the two browsers. **AI’s own browser** is a separate window, out of sight, with its own sign-ins. **Your Chrome** is the one you use every day.",
            zh: "点这一行，能看到两个浏览器。“AI 自己的浏览器”是单独的窗口，平时看不见，登录也是分开的。“你的 Chrome”就是你每天用的那个。",
          },
          {
            en: "For **Your Chrome**, [install the extension](/chrome-extension) and allow the sites Arc may use.",
            zh: "要用“你的 Chrome”，先[安装扩展](/chrome-extension)，再允许 Arc 能用哪些网站。",
          },
        ],
      },
      paragraphs: [
        {
          en: "Say which one you want if it matters, such as “do it in my Chrome”. Passwords, codes and “I’m not a robot” checks are yours to do. [More about the browser](/docs/browser)",
          zh: "想指定用哪个就说一声，比如“在我的 Chrome 里做”。密码、验证码和“我不是机器人”由你自己来。[浏览器的详细说明](/docs/browser)",
        },
      ],
    },
    {
      heading: { en: "If Arc can’t get at a page", zh: "Arc 看不到某个网页时" },
      text: {
        en: "Most of the time the other way works.",
        zh: "多半换另一种方式就行。",
      },
      table: {
        head: [
          { en: "What Arc says", zh: "Arc 怎么说" },
          { en: "What to do", zh: "怎么办" },
        ],
        rows: [
          [
            {
              en: "The site doesn’t let it in, or the results aren’t there",
              zh: "网站不让进，或者看不到结果",
            },
            {
              en: "Ask it to open the page on your computer, or open the address yourself.",
              zh: "让它在你的电脑上打开，或者自己点开网址看。",
            },
          ],
          [
            { en: "The page wants a sign-in", zh: "网页要登录" },
            {
              en: "Ask it to use your Chrome, where you’re signed in already.",
              zh: "让它用你的 Chrome，你在那里已经登录了。",
            },
          ],
          [
            { en: "No computer is connected", zh: "没有连着的电脑" },
            {
              en: "Turn the computer on and check that RemoteArc is running, or [connect one](/docs/install).",
              zh: "打开电脑，看看 RemoteArc 是不是在运行；还没有就[连接一台](/docs/install)。",
            },
          ],
        ],
      },
    },
  ],
  links: [
    ["/docs/arc", "Work with Arc", "使用 Arc"],
    ["/docs/browser", "The browser on your computer", "你电脑上的浏览器"],
    ["/docs/tasks", "Tasks and routines", "任务与例程"],
  ],
};
