import type { DocSection } from "../catalog.js";

/** Who can connect a Google App for now. Told wherever Gmail or Drive is offered. */
export const GOOGLE_APPS_BETA = {
  en: "Google Apps are a beta, by application: Gmail, Google Drive, Google Calendar, Google Docs and Google Sheets connect once your application in Apps is approved. Other Google Apps are not available yet.",
  zh: "Google 应用目前为 Beta，需要申请：Gmail、Google Drive、Google Calendar、Google Docs 和 Google Sheets 在你于 Apps 中提交的申请获批后即可连接。其他 Google 应用暂不可用。",
};

export const appsSections: DocSection[] = [
  {
    heading: { en: "Connect your own account", zh: "连接自己的账号" },
    text: {
      en: "Each App connection links one of your own accounts at a provider such as GitHub, Slack or Linear. Once it is connected, every read and write action RemoteArc supports for that App is available. On the App’s Tools tab you can turn an action off, or have routines wait for your approval before they use it.",
      zh: "每个应用连接对应你在某个服务商（例如 GitHub、Slack 或 Linear）的一个账号。连接后，RemoteArc 为该应用支持的读取和写入操作都会可用。你可以在应用的“工具”标签里关掉某个操作，或让例程在使用它之前先等你批准。",
    },
    list: {
      ordered: true,
      items: [
        { en: "Open Apps and choose the App.", zh: "打开 Apps，选择应用。" },
        {
          en: "OAuth Apps open the provider’s consent page; approve the access it asks for. Some providers, including Runway, need an API credential from that service instead. That credential is separate from a model API key.",
          zh: "OAuth 应用会打开服务商的授权页面，批准它请求的权限。部分服务商（包括 Runway）需要该服务自己的 API 凭证，这和模型 API Key 是两回事。",
        },
        {
          en: "Back in Apps, the account shows as connected. Cloud App actions run from RemoteArc, so they need neither a paired computer nor Arc.",
          zh: "回到 Apps，账号显示为已连接。云端应用操作由 RemoteArc 执行，既不需要配对电脑，也不需要 Arc。",
        },
      ],
    },
    paragraphs: [GOOGLE_APPS_BETA],
  },
  {
    heading: { en: "Ask your AI to use an App", zh: "让 AI 使用应用" },
    text: {
      en: "In your connected AI chat, describe the result and name the App or account to use, for example “find the open GitHub pull request on the billing repo and summarize its changes”.",
      zh: "在已连接的 AI 聊天里说明想要的结果，并指明要用的应用或账号，例如“找到 billing 仓库里那个未合并的 GitHub Pull Request，总结它的改动”。",
    },
    paragraphs: [
      {
        en: "Open an App’s Tools tab in Apps to see every supported action and copy a ready-made instruction for your AI. Only the listed actions are supported, not every feature of the provider, and some also depend on what your provider account allows. Arc can also open the files attached to a Gmail message; turn off “Read one email message” and it reads neither.",
        zh: "在 Apps 中打开应用的“工具”标签，可以看到所有支持的操作，并复制一段给 AI 的现成指令。只有列出的操作受支持，并不覆盖服务商的全部功能，部分操作还取决于你服务商账号的权限。Arc 还能打开 Gmail 邮件里的附件；关掉“Read one email message”，邮件和附件就都读不了。",
      },
      {
        en: "Through MCP, three tools carry every App action: list_apps lists your connected accounts and searches actions by use case, run_app_read_action runs one read-only action, and run_app_write_action runs one change. Your AI client needs the apps:read scope, plus apps:write for changes.",
        zh: "通过 MCP 使用时，所有应用操作都经由三个工具：list_apps 列出已连接账号并按用途搜索操作，run_app_read_action 执行一个只读操作，run_app_write_action 执行一项修改。AI 客户端需要 apps:read Scope，修改还需要 apps:write。",
      },
    ],
  },
  {
    heading: { en: "How actions run and what counts as done", zh: "操作如何执行，怎样算完成" },
    text: {
      en: "Before an action is sent, RemoteArc checks that your AI client has the right scope and that the connection is still valid. The provider must also have granted the underlying permission.",
      zh: "操作发出前，RemoteArc 会核对 AI 客户端是否具备相应 Scope、连接是否仍然有效；服务商也必须已经授予底层权限。",
    },
    list: {
      items: [
        {
          en: "Each action carries a stable request ID, so retrying after a timeout does not create a second issue, message or record.",
          zh: "每个操作带有稳定的请求 ID，超时后重试不会再创建一个 Issue、消息或记录。",
        },
        {
          en: "A connection that was changed or revoked blocks new actions immediately.",
          zh: "连接被更改或撤销后，新操作立即被阻止。",
        },
        {
          en: "Once Arc has read something you did not write, such as an email or a document, it shows you each action that would send, change or delete something, and waits for your answer.",
          zh: "Arc 读过不是你写的内容（例如邮件或文档）之后，凡是会发送、修改或删除东西的操作，都会先给你看，等你答复。",
        },
        {
          en: "When the outcome is unknown, the attempt is kept for you to inspect and is not repeated automatically.",
          zh: "结果不明时，这次尝试会保留供你核查，不会自动重复。",
        },
      ],
    },
    note: {
      en: "Completion is proven by the provider’s acknowledgement and the resulting item, such as the issue link or sent message, not by the AI saying it is done.",
      zh: "完成的依据是服务商的确认和实际产物（例如 Issue 链接或已发送的消息），而不是 AI 说“完成了”。",
    },
  },
  {
    heading: { en: "Manage your connections", zh: "管理账号连接" },
    text: {
      en: "Apps has two views: Available lists Apps you can connect now, and Connected lists the accounts you already have. An App marked Coming soon cannot be connected yet.",
      zh: "Apps 有两个视图：“可连接”列出现在可以接入的应用，“已连接”列出你已有的账号。标注“即将推出”的应用暂时不能连接。",
    },
    list: {
      items: [
        {
          en: "Check: confirms the account can still be reached. Each action still needs its own provider permission.",
          zh: "检查：确认账号仍可访问。每个具体操作仍需要相应的服务商权限。",
        },
        {
          en: "Reconnect: use it when permissions are missing or access has expired. While RemoteArc is in Google’s test phase, Google ends each sign-in after 7 days. If a request to Arc runs into that, its chat shows a card to sign in again, and Arc goes on once you have.",
          zh: "重新连接：权限不足或授权过期时使用。RemoteArc 还在 Google 的测试期间，Google 会让每次授权在 7 天后到期。你交代 Arc 的事如果碰到这种情况，对话里会出现一张重新登录的卡片，登录后 Arc 会接着做。",
        },
        {
          en: "Add account: connect a second account at the same provider.",
          zh: "添加账号：在同一服务商下连接另一个账号。",
        },
        {
          en: "Disconnect: removes the saved credential and blocks new actions through that connection.",
          zh: "断开连接：删除保存的凭证，并阻止通过此连接发起新操作。",
        },
      ],
    },
  },
  {
    heading: {
      en: "How many accounts, and signing in again",
      zh: "能连几个账号，什么时候要重新登录",
    },
    text: {
      en: "Every plan can connect Apps. How many accounts yours can connect is in [the comparison of the plans](/pricing). A routine that uses an App needs Pro or Max.",
      zh: "每个套餐都能连接应用。你的套餐能连几个账号，见[套餐对比](/pricing)。例程要用到应用，需要 Pro 或 Max。",
    },
    paragraphs: [
      {
        en: "While the Google Apps are a beta, Google usually asks you to sign in again after 7 days. Apps then says that the account must be reconnected. Reconnect it there with the same account.",
        zh: "Google 应用还是 Beta 期间，Google 通常每 7 天要你重新登录一次。这时 Apps 里会提示账号需要重新连接。用同一个账号重新连接就行。",
      },
    ],
  },
  {
    heading: { en: "Manage and delete your Google data", zh: "管理和删除你的 Google 数据" },
    text: {
      en: "RemoteArc uses what it reads from Gmail, Drive, Calendar, Docs and Sheets only for what you asked, in a chat or a routine, and for From Arc if you turned it on. The contents are encrypted. They cannot be opened after 7 days, and are then removed, with the documents Arc made in those chats: download one to keep it.",
      zh: "RemoteArc 从 Gmail、云端硬盘、日历、文档和表格读到的内容，只用于你在对话或例程里交代的事，以及你打开了的“Arc 找你”。这些内容加密保存，7 天后无法再打开，随后被清除。Arc 在这类对话里做的文档也会一起清除，想留着请先下载。",
    },
    list: {
      items: [
        {
          en: "Delete sooner: open Apps, choose the Google app, choose Delete saved call data on the account, then confirm. In Arc, the answers it gave and the documents it made after reading that account go too. Nothing in your Google account changes.",
          zh: "提前删除：打开 Apps，选择对应的 Google 应用，在账号上点“删除保存的调用原文”并确认。Arc 在读过这个账号之后写下的回答和做的文档也会一起删除。你的 Google 账号里不会有任何改动。",
        },
        {
          en: "Disconnect: deletes the saved sign-in, asks Google to withdraw RemoteArc’s access, and deletes the saved contents from that account.",
          zh: "断开连接：删除保存的登录凭证，请 Google 撤回 RemoteArc 的访问权限，并删除从该账号保存的内容。",
        },
        {
          en: "Check at Google: the Linked apps page of your Google Account lists every app with access. You can remove RemoteArc’s access there at any time. RemoteArc then reads nothing new. What it saved is removed after 7 days, or at once when you disconnect the account here.",
          zh: "在 Google 那边查看：你的 Google 账号的“关联的应用”页面列出所有能访问的应用，随时可以撤销 RemoteArc 的访问权限。撤销后 RemoteArc 不会再读到新内容；已经保存的内容会在 7 天后清除，在这里断开账号则会立即清除。",
        },
        {
          en: "Tasks, memories and files you chose to save are kept until you delete them where they are.",
          zh: "你选择保存的任务、记忆和文件会一直保留，直到你在各自的位置删除它们。",
        },
        {
          en: "If you used the App from ChatGPT, Claude or another AI, that service may keep what it read in its own chat. Delete the chat there, and check that service’s setting for training on your content.",
          zh: "如果你是在 ChatGPT、Claude 或其他 AI 里使用这个应用，那个服务可能会在它自己的聊天里保留读到的内容。请在那边删除聊天，并看看它的设置里有没有允许用你的内容训练模型。",
        },
      ],
    },
    note: {
      en: "RemoteArc does not sell Google data, use it for ads or use it to train general AI models. The privacy page explains this in full under “Google data and Limited Use”.",
      zh: "RemoteArc 不出售 Google 数据，不用于广告，也不用来训练通用 AI 模型。隐私页的“Google 数据与 Limited Use”一节有完整说明。",
    },
  },
];
