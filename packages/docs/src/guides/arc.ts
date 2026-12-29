import type { DocSection } from "../catalog.js";

export const arcSections: DocSection[] = [
  {
    heading: { en: "Arc and Connect", zh: "Arc 与 Connect" },
    text: {
      en: "Arc is the hosted personal agent in the RemoteArc workspace. It chats, uses real tools on your Apps and computers, and saves one-off Tasks and repeating Routines. Connect is the other entry point: it brings your own AI client to the same Apps and computers through MCP.",
      zh: "Arc 是 RemoteArc 工作空间里的托管个人 Agent，可以对话、在你的应用和电脑上使用真实工具，并保存一次性 Task 和重复的例程。Connect 是另一个入口：通过 MCP 把你自己的 AI 客户端接到同样的应用和电脑上。",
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
        en: "Before a larger task, open Settings → Usage to see the percentage you have used, the day it resets and the limits for one task.",
        zh: "开始较大的任务前，可以在设置 → 用量中查看已经用了百分之几、哪天重置，以及单个任务上限。",
      },
    ],
  },
  {
    heading: { en: "Try it for free", zh: "先免费用" },
    text: {
      en: "An account that has never had a plan or a trial gets a one-time amount of Arc usage, free and without a card. Use it in any chat until it is used up. It does not come back the next month.",
      zh: "从来没有订阅或试用过的账号，有一份一次性的免费 Arc 用量，不用银行卡。在哪个对话里都能用，用完为止，下个月不会再补。",
    },
    paragraphs: [
      {
        en: "It runs on Auto, in chats only. Arc’s work in routines, with friends, in Slack and by voice command, and the messages it sends by itself, need Pro, Max or the trial.",
        zh: "免费用量使用 Auto，只能用在对话里。Arc 在例程、伙伴、Slack、语音指令里做的事，以及它主动发来的消息，需要 Pro、Max 或试用。",
      },
    ],
  },
  {
    heading: { en: "Documents Arc makes", zh: "Arc 做的文档" },
    text: {
      en: "Ask for a report, a letter or a quote, and Arc puts the finished document under its answer. You can look at it there and download it. No computer has to be connected.",
      zh: "让 Arc 写报告、信件或报价单，做好的文档会放在回答下面，可以先预览，再下载。不需要连接电脑。",
    },
    list: {
      items: [
        {
          en: "You get a Word file. Ask for a PDF, or press PDF, and that is made too: up to 20 a day on a plan or trial, and 3 otherwise.",
          zh: "默认给你 Word。要 PDF 就告诉 Arc，或者点 PDF：有套餐或在试用时每天最多 20 份，其他情况每天 3 份。",
        },
        {
          en: "Arc can change a document it made. The new version comes under the new answer, and the old one stays.",
          zh: "Arc 做的文档可以再改。改好的是新的一份，放在新的回答下面，原来那份还在。",
        },
        {
          en: "It does not edit a file you sent. It can make a new document from its words, without its layout and pictures.",
          zh: "你发来的文件，Arc 不会直接改。它可以用里面的文字做一份新的，不带原来的版式和图片。",
        },
        {
          en: "The files are kept for 30 days after you last download them. After that, press Word or PDF to have them made again. Deleting the chat deletes the document.",
          zh: "文件从你最后一次下载起保留 30 天。过期以后点一下 Word 或 PDF，会再做一份。删除对话，文档也一起删除。",
        },
        {
          en: "If your phone app shows no button for a file, open the chat at agent.remotearc.app in the phone’s browser.",
          zh: "手机 App 里如果没有打开文件的按钮，请用手机浏览器打开 agent.remotearc.app 里的这个对话。",
        },
      ],
    },
  },
  {
    heading: { en: "Files you send to Arc", zh: "发给 Arc 的文件" },
    text: {
      en: "A message can carry up to three files: PDF, Word (.docx), Excel (.xlsx), text and code files of up to 20 MB, and PNG or JPEG pictures of up to 2 MB.",
      zh: "一条消息最多带三个文件：PDF、Word（.docx）、Excel（.xlsx）、文本和代码文件每个最大 20 MB，PNG 或 JPEG 图片每张最大 2 MB。",
    },
    list: {
      items: [
        {
          en: "Arc reads a long file by section, the parts your question needs. The file says so when Arc can reach only part of it.",
          zh: "文件很长时，Arc 按章节读，只读问题用得上的部分。如果只能读到一部分，文件上会写明。",
        },
        {
          en: "A PDF can have up to 300 pages.",
          zh: "PDF 最多 300 页。",
        },
        {
          en: "A file with a password cannot be opened. Send a copy without one. For a scan, send pictures of the pages.",
          zh: "有密码的文件打不开，请发一份没有密码的。扫描件请发页面的图片。",
        },
      ],
    },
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
    heading: { en: "Files in your email", zh: "邮件里的附件" },
    text: {
      en: "Ask about a file someone sent to your Gmail, such as when a lease ends, and Arc opens it and answers from it. It reads PDF, Word (.docx), Excel (.xlsx), PowerPoint (.pptx), plain text and CSV files of up to 10 MB, and PDFs of up to 60 pages. Google Apps are a beta: [apply in Apps](/docs/apps), and connect once you are approved.",
      zh: "问到别人发到你 Gmail 里的附件时（例如“合同什么时候到期”），Arc 会打开它，根据里面的内容回答。目前能读 PDF、Word（.docx）、Excel（.xlsx）、PowerPoint（.pptx）、纯文本和 CSV，单个文件最大 10 MB，PDF 最多 60 页。Google 应用是 Beta，要先[在 Apps 里申请](/docs/apps)，批准后才能连接。",
    },
    list: {
      items: [
        {
          en: "Arc opens a file only when your question needs it, and at most five in one request.",
          zh: "只有问题用得上时才会打开附件，一次请求最多读 5 个。",
        },
        {
          en: "A scan, a picture or a file with a password has no text Arc can read. It tells you so.",
          zh: "扫描件、图片和带密码的文件读不出文字，Arc 会直接告诉你。",
        },
        {
          en: "RemoteArc does not keep the file. It keeps the text, encrypted, for 7 days, as it does with the email.",
          zh: "RemoteArc 不保存附件本身，只加密保存读出的文字，和邮件内容一样 7 天后清除。",
        },
      ],
    },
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
          en: "During the trial you have the chosen plan, with its computers, Apps, routines and hosted models. Daily, model and per-task limits still apply.",
          zh: "试用期间你拥有所选套餐的电脑、应用、例程和托管模型。每日、模型和单个任务上限仍然适用。",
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
    heading: { en: "Arc’s friends", zh: "Arc 的伙伴" },
    text: {
      en: "Friends are Arc’s helpers. Each is good at one thing, such as proofreading, looking things up or making spreadsheets. In a chat, type @ and choose who should help. Each friend answers there under its own name and picture.",
      zh: "伙伴是 Arc 的帮手，每个只擅长一件事，比如校对、查资料、做表格。在对话里打 @，选谁来帮忙。每个伙伴都用自己的名字和头像在这个对话里回答。",
    },
    paragraphs: [
      {
        en: "Add one on the Friends page: start with a ready one, make your own, or ask Arc for the help you need. You choose their name, picture and model, and how they should work.",
        zh: "在「伙伴」页添加：可以用现成的，可以自己做一个，也可以告诉 Arc 你缺什么帮手。名字、头像、模型和做事的要求都由你定。",
      },
      {
        en: "A new friend can use no apps or computers until you give them some. Friends share your account’s Arc usage and plan limits, and adding one uses nothing.",
        zh: "新伙伴在你允许之前用不了任何应用和电脑。伙伴共用账号的 Arc 用量和套餐限制，添加伙伴本身不花用量。",
      },
      {
        en: "Teams you saved earlier are at the bottom of the Friends page and work as before.",
        zh: "以前保存的团队在「伙伴」页最下面，照常能用。",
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
