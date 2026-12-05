import type { DocSection } from "../catalog.js";

export const usageAndCostsSections: DocSection[] = [
  {
    heading: { en: "Three separate bills", zh: "三笔独立的费用" },
    text: {
      en: "Using Remote Arc can involve up to three different bills, and none of them pays for the others.",
      zh: "使用 Remote Arc 最多可能涉及三笔不同的费用，彼此不能相互抵扣。",
    },
    list: {
      items: [
        {
          en: "Remote Arc: your plan, AI model credits and Connect tool-call allowance.",
          zh: "Remote Arc：你的套餐、AI 模型 Credits 和 Connect 工具调用额度。",
        },
        {
          en: "Your AI client: for example a ChatGPT or Claude subscription, when you use Connect.",
          zh: "你的 AI 客户端：使用 Connect 时，例如 ChatGPT 或 Claude 的订阅。",
        },
        {
          en: "Third-party Apps: any usage the provider charges to the account you connected.",
          zh: "第三方应用：服务商向你所连接账号收取的用量费用。",
        },
      ],
    },
    paragraphs: [
      {
        en: "Connecting an App does not make its API free. OAuth decides who authorizes the account, not who receives the API bill, and a person’s web subscription to a service can be separate from that service’s API plan or credit balance.",
        zh: "连接应用不代表它的 API 免费。OAuth 决定由谁授权账号，不决定 API 账单由谁承担；一个人在某服务上的网页订阅，也可能和该服务的 API 套餐或积分余额是分开的。",
      },
    ],
  },
  {
    heading: {
      en: "AI model credits and the Connect allowance",
      zh: "AI 模型 Credits 与 Connect 额度",
    },
    text: {
      en: "Arc and Connect are measured differently because the model runs in different places.",
      zh: "Arc 和 Connect 的计量方式不同，因为模型运行的位置不同。",
    },
    list: {
      items: [
        {
          en: "Arc Chat, Slack bot requests, hosted Tasks, Routines and AI teams use your AI model credits and per-run limits.",
          zh: "Arc 聊天、Slack Bot 请求、托管 Task、Routine 和 AI 团队，使用 AI 模型 Credits 并受单次运行限制。",
        },
        {
          en: "Connect counts tool calls. Your external AI client does the reasoning, under its own subscription.",
          zh: "Connect 计算工具调用次数，推理由你的外部 AI 客户端在它自己的订阅下完成。",
        },
      ],
    },
    paragraphs: [
      {
        en: "Free includes 10,000 Connect tool calls a month, and reads and changes (file edits, commands and App actions) count alike. From December 1, 2026, when the calls run out, every Free call pauses until the monthly reset and is refused with MONTHLY_LIMIT_REACHED; start the Pro trial or upgrade to keep going. Pro and Max have no monthly call cap.",
        zh: "Free 每月包含 10,000 次 Connect 工具调用，读取和改动（编辑文件、执行命令和应用操作）同样计数。自 2026 年 12 月 1 日起，调用用完后 Free 的所有调用都会暂停，直到每月重置，并以 MONTHLY_LIMIT_REACHED 拒绝；想继续使用，可以开始 Pro 试用或升级。Pro 和 Max 没有每月调用上限。",
      },
      {
        en: "Trial and paid balances, pending reservations and model rates are in Settings → Plan & usage. A paid plan does not remove per-run limits or prevent a third-party provider outage. If something fails, keep the Run ID and error code when you ask for help.",
        zh: "试用和付费余额、待结算预留以及模型费率都在设置 → 套餐与用量中。付费套餐不会取消单次运行限制，也不能避免第三方服务故障。遇到失败时，向我们求助请附上 Run ID 和错误代码。",
      },
    ],
  },
  {
    heading: { en: "Background commands at once", zh: "同时运行的后台命令" },
    text: {
      en: "A background command is one your AI starts to keep running after its reply, such as a build, a test suite, a dev server or a routine's step. Your plan sets how many run at once across all your computers.",
      zh: "后台命令是 AI 启动后会在回复结束后继续运行的命令，例如构建、测试、开发服务器或例行任务中的一步。你的套餐决定所有电脑合计可以同时运行多少个。",
    },
    list: {
      items: [
        {
          en: "Free runs 1 at once. Paid plans run more; the pricing page lists each plan's number. A coding agent started from the Dashboard counts as one.",
          zh: "Free 同时运行 1 个，付费套餐可以运行更多，具体数量见价格页。从 Dashboard 启动的编程 Agent 也算一个。",
        },
        {
          en: "Reading and editing files, commands that finish within two minutes, browser tasks, Apps and computer use are not background commands and are never held up by this.",
          zh: "读写文件、两分钟内结束的命令、浏览器任务、Apps 和 Computer Use 都不是后台命令，不受这个限制影响。",
        },
        {
          en: "When they are all running, a new one is refused with BACKGROUND_TASK_LIMIT before anything starts. Your AI can wait for one to finish, stop one, or run a short command in the foreground.",
          zh: "名额用满时，新的后台命令会在启动前被拒绝，返回 BACKGROUND_TASK_LIMIT。AI 可以等其中一个结束、停止一个，或把较短的命令改为前台运行。",
        },
      ],
    },
  },
  {
    heading: { en: "Computers on your plan", zh: "套餐里的电脑数量" },
    text: {
      en: "Each plan connects a number of computers; the pricing page lists them. Browser extensions do not count.",
      zh: "每个套餐可以连接一定数量的电脑，具体数量见价格页。浏览器扩展不计入。",
    },
    list: {
      items: [
        {
          en: "Pro and Max can add computers for $4 each a month, from Devices or Settings → Plan & usage. Adding charges today for the rest of the month; from then on extra computers renew monthly.",
          zh: "Pro 和 Max 可以加电脑，每台每月 $4，在「设备」或「设置 → 套餐与用量」里添加。加电脑时今天按本月剩余天数扣款，之后每月续费。",
        },
        {
          en: "Fewer extra computers, or none, take effect at the next renewal: the ones paid for stay until then. Extra computers stop renewing when your plan stops renewing.",
          zh: "减少或取消额外电脑从下次续费起生效，已付费的名额保留到那时。套餐不再续订时，额外电脑也会一起停止续费。",
        },
        {
          en: "Free connects 2 computers and cannot add more; Pro connects more and can add computers.",
          zh: "Free 可以连接 2 台电脑，不能加电脑；Pro 可以连接更多，也可以再加。",
        },
        {
          en: "Above the limit, extra computers stay paired but paused. Choose which ones stay active on the Devices page.",
          zh: "超过上限的电脑仍保持配对，但会暂停。可以在「设备」页选择保留哪几台。",
        },
      ],
    },
  },
  {
    heading: { en: "Invite friends", zh: "邀请好友" },
    text: {
      en: "Share your link from Settings → Invite friends. When a friend signs up through it, connects a computer and their AI uses it successfully once, you both get 5,000 extra Connect calls.",
      zh: "在「设置 → 邀请好友」里分享你的链接。好友通过它注册、连上电脑，并让 AI 成功用它调用一次后，你们各得 5,000 次额外 Connect 调用。",
    },
    list: {
      items: [
        {
          en: "The extra calls are added to that month, or to the next month when the reward comes in a month's last 7 days.",
          zh: "额外调用加到当月；如果奖励在月底最后 7 天内发放，则加到下个月。",
        },
        {
          en: "The friend's computer must not have been used by another Remote Arc account, and the invite must qualify within 30 days of signing up.",
          zh: "好友的电脑不能被其他 Remote Arc 账号用过，并且要在注册后 30 天内完成。",
        },
        {
          en: "You can earn up to 10 rewards a month.",
          zh: "每月最多获得 10 次奖励。",
        },
      ],
    },
  },
  {
    heading: { en: "Who pays for a connected App", zh: "连接的应用由谁付费" },
    text: {
      en: "A connected App bills whatever account you connected, under that account’s own arrangement. Some examples:",
      zh: "连接的应用按你所连接账号自身的计费安排收费。举几个例子：",
    },
    list: {
      items: [
        {
          en: "Runway uses an API key from your own Runway API project and spends that project’s generation credits.",
          zh: "Runway 使用你自己 Runway API 项目的密钥，消耗该项目的生成积分。",
        },
        {
          en: "WhatsApp uses your Business account, phone number and API credential; charges follow your actual Business billing arrangement.",
          zh: "WhatsApp 使用你的 Business 账号、电话号码和 API 凭证，费用按你实际的 Business 计费安排。",
        },
        {
          en: "Vercel, Supabase and Linear connect to your account or workspace with OAuth; hosting, database or workspace charges still follow that account’s plan.",
          zh: "Vercel、Supabase 和 Linear 通过 OAuth 连接你的账号或工作区，托管、数据库或工作区费用仍按该账号的套餐计算。",
        },
      ],
    },
    paragraphs: [
      {
        en: "Each App’s detail page says whether it needs an API account or a separate paid plan. Signing in with OAuth does not buy a subscription or add API credits. Some integrations also share a service limit, so an action can be unavailable even when your own account has allowance left.",
        zh: "每个应用的详情页会说明是否需要 API 账号或单独付费的套餐。OAuth 登录本身不会购买订阅，也不会增加 API 积分。部分集成还受共享服务额度限制，即使你自己的账号还有余量，操作也可能暂时不可用。",
      },
    ],
  },
  {
    heading: { en: "Before a costly action", zh: "执行产生费用的操作前" },
    text: {
      en: "For Runway generation, Remote Arc checks the requested model, duration and maximum estimated credits before the request is sent.",
      zh: "对于 Runway 生成，Remote Arc 会在发送请求前检查所选模型、时长和预估积分上限。",
    },
    note: {
      en: "That estimate is a check on the request, not a spending cap the provider enforces. Use the provider’s own billing controls to limit what the connected account can spend.",
      zh: "这个预估只是对请求的检查，不是服务商强制执行的消费上限。要限制所连接账号的花费，请使用服务商自己的计费控制。",
    },
  },
];
