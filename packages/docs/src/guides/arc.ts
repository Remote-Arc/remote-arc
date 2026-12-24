import type { DocSection } from "../catalog.js";

export const arcSections: DocSection[] = [
  {
    heading: { en: "Arc and Connect", zh: "Arc 与 Connect" },
    text: {
      en: "Arc is the hosted personal agent in the RemoteArc workspace. It chats, uses real tools on your Apps and computers, and saves one-off Tasks and repeating Routines. Connect is the other entry point: it brings your own AI client to the same Apps and computers through MCP.",
      zh: "Arc 是 RemoteArc 工作空间里的托管个人智能体，可以对话、在你的应用和电脑上使用真实工具，并保存一次性 Task 和重复的例程。Connect 是另一个入口：通过 MCP 把你自己的 AI 客户端接到同样的应用和电脑上。",
    },
    paragraphs: [
      {
        en: "With Arc you do not supply a model API key; RemoteArc runs the model, and it counts toward your Arc usage. With Connect, your AI client does the reasoning and RemoteArc counts AI calls instead: each tool call your AI makes is one. Free includes a number of them each month, and paid plans have no monthly cap.",
        zh: "使用 Arc 时，你不需要提供模型 API Key：模型由 RemoteArc 运行，计入你的 Arc 用量。使用 Connect 时，推理由你的 AI 客户端完成，RemoteArc 计算的是 AI 调用次数：你的 AI 每调用一次工具，算一次。Free 每月有固定次数，付费套餐不限次数。",
      },
    ],
  },
  {
    heading: { en: "Models and Arc usage", zh: "模型与 Arc 用量" },
    text: {
      en: "Auto chooses a model for each piece of work, so you can start without picking one. Pro and Max add further configured models; Chat shows which ones you can use.",
      zh: "Auto 会为每项工作选择模型，你不必先挑模型。Pro 和 Max 提供更多已配置的模型，在 Chat 里可以看到有哪些可用。",
    },
    list: {
      items: [
        { en: "Longer conversations use more.", zh: "对话越长，用得越多。" },
        {
          en: "More steps in one run use more.",
          zh: "一次运行的步骤越多，用得越多。",
        },
        {
          en: "Some models use it faster than others for the same step.",
          zh: "不同模型用得快慢不同，同样一步，有的模型用得更多。",
        },
      ],
    },
    paragraphs: [
      {
        en: "Before a larger task, open Settings → Usage to see the percentage you have used, the day it resets and the limits for each run.",
        zh: "开始较大的任务前，可以在设置 → 用量中查看已经用了百分之几、哪天重置，以及单次运行限制。",
      },
    ],
  },
  {
    heading: { en: "Your computers", zh: "你自己的电脑" },
    text: {
      en: "Arc can look at the computers you have paired and choose an eligible one for a task, using the same rules as the device fleet: required tools, platform and trusted folder first, then current load.",
      zh: "Arc 可以查看你已配对的电脑，并为任务选择符合条件的一台，规则与设备调度相同：先看所需工具、平台和可信目录，再看当前负载。",
    },
    paragraphs: [
      {
        en: "Arc does not assume a project exists on another computer and does not move files between computers. Whichever computer is chosen enforces its own current local policy.",
        zh: "Arc 不会假设另一台电脑上也有同一个项目，也不会在电脑之间搬移文件。无论选中哪台电脑，都按它当前的本地策略执行。",
      },
    ],
  },
  {
    heading: { en: "Your 7-day trial", zh: "7 天试用" },
    text: {
      en: "Start a 7-day trial of Pro or Max, monthly or yearly, from the pricing page or Settings → Billing. It includes Arc usage for the trial, shown at checkout, and saves a payment method there. When the trial ends it becomes the plan you chose and the card is charged, unless you cancel renewal in Settings → Billing first.",
      zh: "在价格页或设置 → 套餐与账单中开始 Pro 或 Max（月付或年付）的 7 天试用。试用自带一份 Arc 用量，结账页会写明；结账时需保存付款方式。试用结束后会转为所选套餐并扣费，除非你提前在设置 → 套餐与账单中取消续费。",
    },
    list: {
      items: [
        {
          en: "There is one trial per account. Accounts that have paid for a subscription before cannot start one.",
          zh: "每个账号只能试用一次；曾经付费订阅过的账号不能再开始试用。",
        },
        {
          en: "During the trial you have the chosen plan, with its computers, Apps, routines and hosted models. Daily, model and per-run limits still apply.",
          zh: "试用期间你拥有所选套餐的电脑、应用、例程和托管模型。每日、模型和单次运行上限仍然适用。",
        },
        {
          en: "The trial's Arc usage is the same for Pro and Max, and ends with the trial. No reminder email is sent before the first charge, so cancel in time if you do not want to continue.",
          zh: "试用的 Arc 用量，Pro 和 Max 一样多，随试用结束而失效。首次扣费前不会发送提醒邮件，如不想继续请及时取消。",
        },
        {
          en: "Connect keeps its own allowance throughout.",
          zh: "Connect 始终使用自己的独立额度。",
        },
      ],
    },
  },
  {
    heading: { en: "Plans, billing and extra usage", zh: "套餐、账单与额外用量" },
    text: {
      en: "Settings → Billing shows your plan, payment method and invoices, where you can cancel renewal. Settings → Usage shows the percentage of your Arc usage you have used, the day it resets, any extra usage and your AI calls. Stripe processes the payments.",
      zh: "设置 → 套餐与账单显示你的套餐、付款方式和账单记录，也可以在这里取消续费；设置 → 用量显示 Arc 用量已经用了百分之几、哪天重置、还有多少额外用量，以及 AI 调用次数。付款由 Stripe 处理。",
    },
    list: {
      items: [
        {
          en: "Pro and Max include Arc usage every month. Max includes 5 times as much as Pro. What you have not used does not carry over, also on a yearly plan.",
          zh: "Pro 和 Max 每月都有一份 Arc 用量，Max 是 Pro 的 5 倍。没用完的不顺延，年付也一样。",
        },
        {
          en: "You can buy extra usage for when the month's is used up. It does not expire, but using it needs an active paid plan.",
          zh: "每月的用完了，可以买额外用量。它不过期，但要有付费套餐才能用。",
        },
        {
          en: "An upgrade takes effect at once, prorated. A downgrade, or a switch from yearly to monthly, takes effect at the end of the current period. Monthly and yearly plans both renew.",
          zh: "升级立即生效并按比例计费；降级或从年付改为月付在当期结束时生效。月付和年付套餐都会自动续费。",
        },
        {
          en: "Usage is added only after the payment is verified, not when the checkout page returns.",
          zh: "付款核验后用量才会到账，结账页面跳回本身不会发放。",
        },
        {
          en: "When it all runs out, Arc stops. You are never charged automatically for going over. A refund takes back what is left of the usage it paid for.",
          zh: "全部用完后，Arc 会停下来，不会自动收取超额费用。退款时，那笔付款带来的用量，没用完的部分会收回。",
        },
      ],
    },
  },
  {
    heading: { en: "AI teams (Beta)", zh: "AI 团队（Beta）" },
    text: {
      en: "AI teams let you create several agents, each with a name, avatar, role, model and scoped access. Give Arc your goal in Chat: it hands out the work and brings the results back to that conversation.",
      zh: "AI 团队可以创建多个 Agent，每个都有名字、头像、职责、模型和限定的访问范围。在 Chat 里把目标告诉 Arc，它来分配工作，再把结果带回这个对话。",
    },
    paragraphs: [
      {
        en: "You can also ask Arc in Chat to prepare an agent. Arc shows an editable profile card; nothing is created until you confirm, and creating a profile does not start any work.",
        zh: "也可以在 Chat 里让 Arc 准备一个智能体。Arc 会展示可编辑的资料卡，你确认前不会创建；创建资料也不会自动开始工作。",
      },
      {
        en: "Agent messages and the handoffs they are allowed to make stay visible to you. Teams share your account’s Arc usage and plan limits; they do not need a separate budget, a deadline or overnight tasks.",
        zh: "智能体之间的消息和它们被允许的交接，你都能看到。团队共用账号的 Arc 用量和套餐限制，不需要单独的预算、截止时间或隔夜任务。",
      },
    ],
  },
  {
    heading: { en: "Arc in Slack", zh: "在 Slack 中使用 Arc" },
    text: {
      en: "The RemoteArc bot is another way to talk to Arc, from Slack. Each Slack user links their own Arc account, and separate Slack threads keep separate task contexts. The Slack guide covers setup.",
      zh: "RemoteArc Bot 让你在 Slack 里和 Arc 对话。每位 Slack 用户关联自己的 Arc 账号，不同的 Slack 线程保留各自的任务上下文。设置方法见 Slack 指南。",
    },
  },
];
