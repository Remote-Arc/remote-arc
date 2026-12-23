// The cloud service's release history: the Dashboard, the website and the
// hosted service behind the AI clients, which reach production together from
// master. The Agent and the desktop apps have their own versions in
// CHANGELOG.md; the website's /releases shows both by date, and the
// Dashboard's Overview announces the newest cloud release once.
//
// A release is named for its first day (UTC), "2026.11.30", newest first. We
// ship several times a day, but this page groups a week of changes into one
// release, shown on /releases by its days (from 2026.11.30 on; earlier ones
// keep their old names):
// - While the newest release is under 7 days old, add a change to it, merging
//   lines on the same topic, and update its title when the main news changes.
// - After that, start a new release named for the day it reaches production.
// - No ".2" releases, at least 7 days apart.
//
// Only product changes go in: a new feature, a change in what something does,
// a fix people would notice, a plan or price change. Leave out website and docs
// copy, screenshots, looks (animations, colours, logos, spacing, wording), the
// brand's spelling, and fixes nobody would notice. One plain sentence or two
// for each; a release is not a list of everything that shipped.
//
// This page is public, so each line says what people can now see or do, never
// how it was built:
// - A security fix is only ever "Security improvements", with no detail.
// - Nothing internal: no internal addresses or API paths, error codes, table or
//   other internal names, abuse rules, rate-limit values, infrastructure or
//   vendors, or business figures.
// The website's cloud-releases test checks the shape and those words.

export type Localized = { en: string; zh: string };

export type CloudRelease = {
  /** Its day, YYYY.MM.DD. Releases before 2026.11.30 may carry .2 and up for a later release that day. */
  version: string;
  /** The same day, YYYY-MM-DD. */
  date: string;
  /** A few words on the main changes; the Overview banner shows it. */
  title: Localized;
  changes: Localized[];
};

export const CLOUD_RELEASES: CloudRelease[] = [
  {
    version: "2026.12.21",
    date: "2026-12-21",
    title: {
      en: "Claude Fable 5.2 in Arc, browsers you can tell apart, Allow pages that say who asks, and the Mac app for a Mac",
      zh: "Arc 支持 Claude Fable 5.2、分得清的浏览器、说明是谁在请求的“允许”页面，以及添加 Mac 时的 Mac 客户端",
    },
    changes: [
      {
        en: "In the Dashboard, Arc's answers on Auto and the Claude models now appear as they are written, so you can start reading sooner.",
        zh: "在控制台里用 Auto 或 Claude 模型时，Arc 的回答现在边写边显示，不用等全部写完才看到。",
      },
      {
        en: "Claude Opus 5.6 and Claude Sonnet 5.6 are now in Arc's model menu. Opus 5.5 and Sonnet 5.5 stay, and your chats keep the model you chose for them.",
        zh: "Arc 的模型菜单新增 Claude Opus 5.6 和 Claude Sonnet 5.6。Opus 5.5 和 Sonnet 5.5 仍然可以选，已有的对话继续用你选的模型。",
      },
      {
        en: "Pause all AI now stops everything: AI apps, routines, coding agents and their commands. It lists them first, then shows each computer; an offline one stops when it connects. Pausing one routine also stops the command it is running.",
        zh: "“暂停所有 AI”现在会停下全部工作：AI 应用、例程、编程 Agent 和它们留在后台的命令。按之前先列出会停什么，之后逐台显示结果；离线的电脑一连上就会停下。只暂停一个例程时，它正在运行的命令现在也会停下。",
      },
      {
        en: "When you near your monthly calls or Credits, or all your computers are in use, a small Upgrade button there shows what the next plan adds. On a paid plan you can also add only Credits or one computer. Nothing is charged until you confirm.",
        zh: "本月调用或 Credits 快用完，或者电脑数已满时，那个数字旁边会出现一个小的“升级”按钮，点开就能看到下一个套餐多了什么，付费套餐还可以只加 Credits 或一台电脑。确认之前不会扣款。",
      },
      {
        en: "When your Credits run out, sending Arc a message no longer says your trial has ended. It shows what is used up and how to go on, and keeps your message.",
        zh: "Credits 用完后给 Arc 发消息，不再误说试用已结束，而是说明用完了什么、怎么继续，并保留你写的消息。",
      },
      {
        en: "When a change in Settings does not go through, it now says why in plain words, next to what you changed.",
        zh: "设置里的更改没有成功时，现在会在旁边用一句话说明原因。",
      },
      {
        en: "Checkout now opens on the plan you picked and lists what it includes. You are charged today and every model in Arc opens. From a free trial button you choose the trial, on Auto, or paying today; each says what is charged and when.",
        zh: "结账页现在直接打开你选的套餐，列出它包含什么；今天付款，马上使用 Arc 的全部模型。从“免费试用”按钮进来时，可以选择先试用（使用 Auto）或直接开通。两种方式都写明什么时候扣多少钱。",
      },
      {
        en: "The pricing page is easier to take in: Free, Pro and Max fit on one screen, with the price and the button first and one short line for each thing you get.",
        zh: "定价页更好读了：Free、Pro 和 Max 一屏就能看完，价格和按钮在最前面，每项内容只写一行。",
      },
      {
        en: "If the payment form is slow or can't open, checkout now says why and what to do. An expired form is replaced by itself, and an order that may be paid shows its status. A payment method's form in Settings can now be reloaded.",
        zh: "付款表单加载慢或打不开时，结账页现在会说明原因和该怎么做：过期的表单会自动换成新的；可能已经付过款的订单会直接显示它的状态。在设置里更换付款方式时，表单现在也能重新加载。",
      },
      {
        en: "During a Pro or Max trial, you can start your plan early from Arc or Settings → Billing, also when your trial Credits run out. Once paid, its Credits arrive, every model opens and unused trial Credits stay until the trial would have ended.",
        zh: "Pro 或 Max 试用期间，现在可以从 Arc 或“设置 → 套餐与账单”提前开始正式套餐，试用 Credits 用完时也可以：付款成功后套餐 Credits 到账、Arc 开放全部模型，剩余的试用 Credits 保留到原定试用结束日。",
      },
      {
        en: "You can now use a promo code for Pro as well as Max, when you pay by the month.",
        zh: "按月付款时，优惠码现在除了 Max，也能用于 Pro。",
      },
      {
        en: "Each routine that needs you now says why in plain words and has a button to settle it. You can restore a failed, turned-off or ended routine, mark one as handled, or delete it with its runs, on the Routines page.",
        zh: "需要你处理的例程，现在每个都用大白话说明原因，并有直接处理的按钮。失败、已停用或已到期的例程可以恢复，也可以标为已处理，或连同运行记录一起删除，都在“例程”页里。",
      },
      {
        en: "A routine now opens on its own page. At the top: how it is, when it runs next, and, if it stopped, which step, why and what to press. Below: each run with what its steps printed, the steps, and its schedule.",
        zh: "例程现在有自己的页面。顶部写明它现在的状态、下次什么时候运行；如果停了，会写明停在哪一步、为什么、该按什么。下面是每次运行里各步的输出、它要做的步骤，以及运行计划。",
      },
      {
        en: "New routine is simpler: write what it should do and when, or start from an idea, then pick Arc, ChatGPT or Claude to set it up.",
        zh: "新建例程更简单了：写下要做什么、什么时候做，或者选一个点子，再选择由 Arc、ChatGPT 还是 Claude 来设置。",
      },
      {
        en: "Each routine's page now says where its notifications go. When a routine fails and won't run again, you now hear of it where you chose to get failed runs and, on Pro and Max, on your phone.",
        zh: "每个例程的页面现在会写明通知发到哪里。例程失败后不再运行时，现在会通知到你选择接收运行失败通知的地方；Pro 和 Max 还会推送到手机。",
      },
      {
        en: "When your plan or trial ends, a routine you made in chat now shows under Needs you with what ended and when it paused. Once you have a plan again, one press resumes it at its next time.",
        zh: "套餐或试用到期后，在对话里创建的例程现在会出现在“需要你处理”里，写明什么到期了、从什么时候起暂停。套餐恢复后，点一下就从下一次时间继续运行。",
      },
      {
        en: "You can now edit a routine on its page: its name, its days, time and time zone or how often it runs, its end date, and automatic repair. You no longer save a new one to change these.",
        zh: "现在可以在例程页面直接编辑：名字、哪几天、几点、时区或间隔、结束日期，以及自动修复。不用再为这些重新创建一个。",
      },
      {
        en: "When you ask for your account to be deleted, your routines stop at once. 30 days later your routines, agent conversations, Arc chats and memory go with it. Cancel in time and everything is still there.",
        zh: "申请删除账户后，你的例程会立即停止运行；30 天后，例程、编程 Agent 的对话、Arc 的对话和记忆会随账户一起删除。在此之前撤回，内容都还在。",
      },
      {
        en: "On the Free plan, your first Arc chat is now free until its 20 Credits are used: keep talking in that chat instead of stopping after one task. Other chats still need the free trial or a plan.",
        zh: "Free 账号的第一次 Arc 对话现在可以一直免费聊，直到用完 20 Credits，不再只能完成一个任务。其他对话仍需开启免费试用或订阅。",
      },
      {
        en: "Live Desktop has a Quality menu, on the web and in the phone app: Automatic, the best in your plan, or 720p to use less data. When nobody uses it for 5 minutes, or 15 if you choose so in Settings, it drops to 720p until you are back.",
        zh: "实时桌面新增“画质”菜单，网页和手机 App 都有：自动、套餐最高画质，或更省流量的 720p。5 分钟没人操作，画面会降到 720p，你一动就恢复；也可以在“设置”里改成 15 分钟。",
      },
      {
        en: "On a Mac, adding a computer in the Dashboard now suggests the Mac app: download it, sign in, and it connects that Mac by itself. The Terminal command is still offered below it.",
        zh: "在 Mac 上添加电脑时，Dashboard 现在推荐 Mac 客户端：下载、登录后，它会自动连接这台 Mac。终端命令仍在下方提供。",
      },
      {
        en: "A browser you add is named for its browser and system, such as “Chrome on Mac”, and you can rename it while adding it, so you and your AI can tell your browsers apart. Adding one no longer shows computer settings.",
        zh: "新添加的浏览器会按浏览器和系统命名，比如“Mac 上的 Chrome”，添加时也可以改名，你和 AI 都能分清不同的浏览器。添加浏览器时不再出现电脑的设置。",
      },
      {
        en: "Pairing now tells you when your computer is connected, and shows your first AI on the same page as soon as you connect it. Adding extra computers ends with what was charged and what renews.",
        zh: "配对时，页面会告诉你电脑已经连上；接着连接第一个 AI，连上后同一页也会马上显示。增加电脑后，会列出这次扣了多少、之后怎么续订。",
      },
      {
        en: "When a sign-in does not finish, the page now says what to do and leads back to sign in. Pressing a button twice while you sign in by email no longer loses the code or the sign-in, and the button shows it is working.",
        zh: "登录没有完成时，页面会说明该怎么做，并可以直接返回登录。用邮箱登录时连按两次按钮，不会再因此收不到验证码或登不进去，按钮也会显示正在处理。",
      },
      {
        en: "When your AI asks to use a site in your browser, the Allow page shows which AI connection asked, with the same name and code as under AI connections, and what it was trying to do.",
        zh: "AI 请求在你的浏览器里使用某个网站时，“允许”页面会显示是哪个 AI 连接在请求（名称和识别码与“AI 连接”里一致），以及它想做什么。",
      },
      {
        en: "When a free trial can't start, the page after checkout now says why and what to do next: try the card again, use another card, or subscribe without a trial.",
        zh: "免费试用无法开通时，结账后的页面会说明原因和下一步：重试这张卡、换一张卡，或直接订阅。",
      },
      {
        en: "When you update your payment method and your bank declines the card, Billing now says so, instead of asking you to finish a verification, and tells you how to enter a card directly instead of one saved in Link.",
        zh: "更新付款方式时如果银行拒绝了这张卡，“套餐与账单”现在会直接说明，不再提示去完成验证，并告诉你如何不用 Link 里保存的卡、直接输入卡号。",
      },
      {
        en: "When Arc can't take a message, such as one sent outside your free chat, the Dashboard and apps now say why and keep it in the box, with a way back to your free chat while it has Credits, or a Pro trial on the Dashboard and desktop app.",
        zh: "Arc 无法接收消息时（比如在免费对话之外发消息），Dashboard、桌面 App 和手机 App 现在会说明原因，把消息留在输入框里；免费对话还有 Credits 时，可以一键回到那个对话。Dashboard 和桌面 App 还可以开启 Pro 试用。",
      },
      {
        en: "When you come back to Live Desktop on a phone or open it again on a page, the picture has the quality it says. Before, it could stay on the data saver of the view you had left.",
        zh: "在手机上回到实时桌面，或在网页上重新打开时，画面的清晰度现在和界面显示的一致。以前可能会一直停在上一个画面的省流量模式。",
      },
      {
        en: "On the phone, a notification about a step your AI needs opens Live Desktop with mouse and keyboard on, and there is one Live Desktop however many you tap. Live Desktop also tries again by itself before it says it can't connect.",
        zh: "在手机上点开“AI 需要你”的通知，实时桌面会直接打开鼠标和键盘；点多少次都只有一层。连不上时，实时桌面会先自己重试，再提示原因。",
      },
      {
        en: "In Live Desktop on the Dashboard, a step your AI needs from you is now one line at the top that you can open, and after you answer it says what the AI does next. The phone app gets this in its next version.",
        zh: "在 Dashboard 的实时桌面里，AI 需要你做的事现在只在顶部占一行，点开可以看全文；回答后会告诉你 AI 接下来做什么。手机 App 会在下一个版本加上。",
      },
      {
        en: "You can turn desktop control on or off while a computer is offline, in the Dashboard and the phone app; it applies when it connects. Other changes made offline no longer turn off its desktop control or Browser tasks.",
        zh: "电脑离线时，现在也能在 Dashboard 和手机 App 里打开或关闭它的桌面控制，电脑下次连接时生效。离线时改动其他设置，也不会再把它的桌面控制或浏览器任务一起关掉。",
      },
      {
        en: "On Pro, Arc now works with the model you choose, such as Claude Sonnet or GPT. Before, a message sent with a chosen model failed and only Auto worked.",
        zh: "Pro 用户在 Arc 里自己选的模型（比如 Claude Sonnet 或 GPT）现在可以正常使用。之前选了模型后发送会失败，只有 Auto 能用。",
      },
      {
        en: "Arc can now work with Claude Fable 5.2, and Claude models come first in the model menu. Asked which model it is, Arc names the model it runs on.",
        zh: "Arc 现在可以使用 Claude Fable 5.2，模型菜单里 Claude 模型排在最前。问 Arc 是什么模型时，它会说出自己运行的模型。",
      },
      {
        en: "Arc now also offers Claude Opus 5.6 and Sonnet 5.6, at the same price as 5.5. 5.5 stays available.",
        zh: "Arc 新增 Claude Opus 5.6 和 Sonnet 5.6，价格和 5.5 一样。5.5 照常可用。",
      },
      {
        en: "A new free trial now gives you all of its Credits as it starts, instead of some first and the rest later. The model menu also shows your first charge date. Trials started before this change keep unlocking their Credits as before.",
        zh: "新开始的免费试用现在开通时就一次发放全部试用 Credits，不再先给一部分、之后再解锁。模型菜单也会显示首次扣费的日期。在此之前开始的试用，仍按原来的方式解锁。",
      },
      {
        en: "Turning on the terminal for a computer now turns on file editing too, since commands can already change files and file edits can be undone. A computer that has the terminal on and editing off keeps that until you turn editing on.",
        zh: "为电脑打开终端时，文件编辑现在会一起打开：命令本来就能改文件，而用文件编辑改的可以撤销。已经开着终端、关着编辑的电脑保持原样，直到你打开编辑。",
      },
      {
        en: "Arc's chat shows your message and empties the box the moment you send, and puts back one that doesn't go through. It follows the reply without jumping, stays put while you read above, and loads older messages at the top, on the phone too.",
        zh: "Arc 对话一点发送，消息立刻出现、输入框立刻清空，没发出去的会放回输入框。回复时平稳跟随不跳动，往上翻看时停在原处，翻到顶部会接着加载更早的消息，手机上也一样。",
      },
      {
        en: "When Arc waits for you to allow a step, the card you answer now always appears by itself. Sometimes it only showed after you reloaded the page.",
        zh: "Arc 等你批准某一步时，要你回答的卡片现在总会自己出来。以前有时要刷新页面才会显示。",
      },
      {
        en: "A computer's access level now has the same name and description in the Dashboard, the phone app and the desktop app, and says when the terminal or other skills are on beyond it, so it never looks read-only when it isn't.",
        zh: "电脑的访问级别在 Dashboard、手机 App 和桌面 App 里用同样的名称和说明，并会注明另外开着的终端或其他技能，不会在其实能改文件时看起来像只读。",
      },
      {
        en: "A long Arc task no longer stops partway because it used up its tokens. It goes on until it is done, your Credits run out, or it reaches your plan's steps or time. When a trial's Credits run out, Arc now says so.",
        zh: "Arc 的长任务不会再因为 token 用完而中途停下，会一直做到完成；只有 Credits 用完，或达到套餐的单次步数或时长时才会停。试用的 Credits 用完时，Arc 现在会直接说明。",
      },
      {
        en: "When a background task finishes by itself, your AI can start the next one right away, without waiting for the computer's next update.",
        zh: "后台任务自己结束后，AI 现在可以马上启动下一个，不用等电脑下一次上报。",
      },
      {
        en: "When all your plan's background tasks are running, your AI now sees which ones run on that computer, even from another chat, so it can wait for one or ask you to stop it. It also gets the valid choices after picking a wrong folder or skill.",
        zh: "套餐允许的后台任务都在运行时，AI 现在能看到这台电脑上正在运行哪些任务（包括其他对话启动的），可以等其中一个结束，或先问你再停止。AI 选错文件夹或技能时，也会直接得到可用的选项。",
      },
      {
        en: "When RemoteArc can't tell for a moment which computers are connected, the Dashboard still shows everything else and says the status is unknown. Reloading a page no longer stops your computers from loading for up to a minute.",
        zh: "RemoteArc 暂时无法确认哪些电脑在线时，Dashboard 会照常显示其他内容，并标明状态未知，不再整页刷新失败。刷新页面后，也不会再有长达一分钟加载不出电脑的情况。",
      },
      {
        en: "Signing in is harder to get stuck on: the email page finishes its security check before sending, says why a code wasn't sent or didn't work, and accepts a code pasted with spaces. Passkey recovery codes sign you in again.",
        zh: "登录不再容易卡住：邮箱登录页会先完成安全检查再发送，验证码没发出或不能用时会说明原因，粘贴带空格的验证码也能识别。Passkey 恢复码也能重新用来登录了。",
      },
      {
        en: "The sign-in pages and the sign-in code email are now in Chinese as well as English. They follow your browser's language, and you can switch at the bottom of the page.",
        zh: "登录页和登录验证码邮件现在有中文了，会跟随浏览器的语言，也可以在页面底部切换。",
      },
      {
        en: "The language you choose in Settings → Appearance now also applies to RemoteArc's emails and routine results. If you chose Chinese earlier and still get them in English, choose it there once more.",
        zh: "在“设置 → 外观与语言”里选的语言，现在也用于 RemoteArc 发给你的邮件和例程结果。如果以前切换过中文但收到的还是英文，在那里再点一次“中文”就可以。",
      },
      {
        en: "In a phone's browser, Devices, Routines, AI connections and Security now fit the screen: names and explanations are no longer cut off, buttons are easier to tap, and each routine shows when it runs next.",
        zh: "用手机浏览器打开时，“设备”“例程”“AI 连接”和“安全”页面现在适合手机屏幕：名称和说明不再被截断，按钮更好点，每个例程也会显示下次运行的时间。",
      },
      {
        en: "If you had chosen light mode, the page where you let an AI use your account was hard to read. It is now clear.",
        zh: "选了浅色模式时，允许 AI 使用你账号的那一页文字看不清，现在已修好。",
      },
      {
        en: "A computer's access levels now say what they do: Read only, Edit files and Full access, in place of Safe, Developer and Full. What each one allows has not changed.",
        zh: "英文界面里，电脑的权限级别改成直接说明能做什么：Read only、Edit files 和 Full access，取代 Safe、Developer 和 Full。每一级能做的事不变，中文名称也不变。",
      },
      {
        en: "When an alert says a computer was added and it wasn't you, Remove now removes that computer on the spot, once you confirm. Removing a computer anywhere else also clears its alert and the approvals it was waiting for.",
        zh: "收到“新电脑已加入你的账户”的提醒、但不是你加的，点“移除”并确认后，现在会当场移除那台电脑。在别处移除电脑时，它的提醒和还在等你批准的请求也会一起消失。",
      },
      {
        en: "The Devices page shows how many of your plan's computers are in use and the state of each. Press anywhere on a device to open its settings in their own window. Reconnect is gone: a computer that is on and online comes back by itself.",
        zh: "“设备”页会显示套餐里的电脑用了几台，以及每台现在的状态。点卡片的任意位置，就能在单独的窗口里打开这台设备的设置。“重新连接”按钮已去掉：电脑开机并联网后，通常会自己连回来。",
      },
      {
        en: 'In a computer\'s settings, what a "?" explains is no longer cut off at the edge, and the settings no longer slide sideways.',
        zh: "在电脑的设置里，“?”的说明不再被边缘切掉，内容也不会再左右滑动。",
      },
      {
        en: "When a connected computer does not answer, the Dashboard says so after a few seconds and offers Try again, for its processes, log, undo history and folders. Before, you waited most of a minute first.",
        zh: "电脑连着却没有回应时，控制台现在几秒后就会说明，并给出“再试一次”；查看进程、日志、撤销历史和选择文件夹都是这样。以前要先等将近一分钟。",
      },
      {
        en: "When a computer's connection drops while your AI is using it, your AI now usually hears about it sooner. It is told that the step may have been done already and to check before repeating it.",
        zh: "AI 正在使用一台电脑时，如果连接断了，AI 现在通常能更快知道，并会被告知这一步可能已经完成，要先检查再决定是否重做。",
      },
      {
        en: "You can invite someone to your team again after their invitation has expired.",
        zh: "团队邀请过期后，可以再次邀请同一个人。",
      },
      { en: "Security improvements.", zh: "安全性改进。" },
    ],
  },
  {
    version: "2026.12.14",
    date: "2026-12-14",
    title: {
      en: "Routines that run with your computers off, and voice commands in Live Desktop",
      zh: "电脑关机也能运行的例程，以及实时桌面语音指令",
    },
    changes: [
      {
        en: "During a Pro or Max free trial, Arc runs on Auto until your first payment, a top-up included, and the model menu shows the other models as locked. Trials started before this change, and plans kept after a trial, aren't limited.",
        zh: "Pro 或 Max 免费试用期间，Arc 在首次付款（包括购买 Credits）前使用 Auto，模型菜单会把其他模型显示为已锁定。在此之前开始的试用，以及试用结束后继续使用的套餐，不受此限制。",
      },
      {
        en: "A free trial now starts with part of its Credits. The rest unlock after your first day, once you've connected a computer and used it, or as soon as you pay for anything.",
        zh: "免费试用开始时先发放一部分 Credits，注册满一天、连接电脑并使用过一次后，或完成任意一笔付款后，其余部分就会解锁。",
      },
      {
        en: "Live Desktop on a Mac at its login window shows it as pictures instead of trying to start video, and switches to video by itself once you sign in. Live Desktop also returns to video by itself after the computer reconnects.",
        zh: "Mac 停在登录窗口时，实时桌面会用图片显示登录窗口，不再尝试开启视频；登录后会自动切换为视频。电脑重新连接后，实时桌面也会自动恢复视频。",
      },
      {
        en: "A slow refresh can no longer replace a newer device status on the Dashboard. The device list retries brief connection failures and no longer shows a disconnected background Agent as running.",
        zh: "Dashboard 刷新较慢时，旧结果不会再覆盖更新的设备状态。设备列表遇到短暂的连接故障会自动重试，也不会再把已经断开的后台 Agent 显示为运行中。",
      },
      {
        en: "Live Desktop now shows you your whole screen, password managers and password prompts included, so you can answer a prompt from the Dashboard or phone. Your AI never sees them, and RemoteArc tells you when an AI runs into one.",
        zh: "实时桌面现在会显示完整的屏幕，包括密码管理器和密码框，你可以在 Dashboard 或手机上直接处理密码框。AI 永远看不到它们；AI 遇到密码框时，RemoteArc 会通知你。",
      },
      {
        en: "Settings has separate Billing and Usage pages: your plan, payment and invoices in one, this month's Credits, calls and data transfer in the other. In the phone app, Manage on remotearc.app opens your billing on one page, signed in.",
        zh: "设置里的“套餐与账单”和“用量”分成了两页：一页是套餐、付款和账单记录，另一页是本月的 Credits、调用和数据传输。在手机 App 里，“在 remotearc.app 管理”会直接打开只有账单的一页，并且已经登录。",
      },
      {
        en: "Light mode is now a softer, warm paper tone instead of bright white, and Settings → Appearance lets you choose from four tones, as it does for dark mode.",
        zh: "浅色模式不再是刺眼的纯白，改为柔和的暖纸色；和深色模式一样，可以在“设置 → 外观”里从四档中选择。",
      },
      {
        en: "In Agent Orchestration, Claude Code's questions show as a card with choices, and it carries on in the same reply. Its card and Arc's ask one question at a time, with a review before you send. It can also suggest your next message.",
        zh: "在 Agent 编排里，Claude Code 的提问会显示成带选项的卡片，回答后它在同一次回复里继续。它和 Arc 的问题卡片现在一次问一个问题，发送前可以检查回答。它还会建议你的下一条消息。",
      },
      {
        en: "In Agent Orchestration's Focus, Split and Grid, Send and Stop stay inside each agent's message box however narrow it is. A narrow box shows the mode as its icon; hover it to see the mode's name.",
        zh: "在 Agent 编排的“主次”“左右”和“四宫格”布局里，无论 Agent 的消息框多窄，“发送”和“停止”都完整显示在框内。窄的消息框只显示模式图标，把指针移到上面即可看到模式名称。",
      },
      {
        en: "Routines can run with your computers off: App actions, checks of a public web page and notifications run on RemoteArc. The Routines page, in Connect and Arc, says where each one runs and whether a computer must be on.",
        zh: "例程现在可以在电脑关机时运行：App 操作、检查公开网页和发送通知都由 RemoteArc 执行。Connect 和 Arc 里的“例程”页会写明每个例程在哪里运行、是否需要电脑开机。",
      },
      {
        en: "On each App's page, set each action to Always allow (the default), Needs approval or Never. Never turns it off everywhere, and Needs approval stops a routine at that step until you confirm.",
        zh: "在每个 App 的页面里，可以把每个操作设为“始终允许”（默认）、“需要批准”或“禁止”。“禁止”在任何地方都不能用；“需要批准”会让例程停在这一步，等你确认。",
      },
      {
        en: "New routines wait for your confirmation on every run before a step your AI marked as sending, publishing, paying or deleting outside your computer, unless you ask otherwise when you create one. Existing routines are unchanged.",
        zh: "新建的例程遇到 AI 标记为会在电脑之外发送、发布、付款或删除的步骤时，每次运行都会先等你确认，除非你在创建时另有要求。已有的例程不受影响。",
      },
      {
        en: "Routines can run every day or on the weekdays you choose, in your time zone, and, if you ask, on another of your computers when theirs is off. A failed Arc routine tries again next time and pauses after three failures in a row.",
        zh: "例程可以按你的时区，每天或在你选的星期几的某个时间运行；如果你要求，电脑关机时还能换你的另一台电脑运行。Arc 例程运行失败后会在下次时间再试，连续三次失败才会暂停。",
      },
      {
        en: "Voice commands in Live Desktop (Dashboard and phone app): say what to do, such as “Minimize Safari”, and the AI starts when you stop, one command after another. You can correct or stop it. It asks before it sends, buys, deletes or posts.",
        zh: "实时桌面支持语音指令（Dashboard 和手机 App）：说出要在这台电脑上做什么，比如“把 Safari 缩小”，说完 AI 马上开始做，一条接一条说也不用等。可以随时修改或停下；发送、购买、删除或发布之前仍会先问你。",
      },
      {
        en: "When a voice command hears nothing, or the microphone or speech recognition isn't working, it says so and lets you type the command instead.",
        zh: "语音指令没有听到声音，或麦克风、语音识别用不了时，会说明原因，并可以改为打字输入指令。",
      },
      {
        en: "Arc starts on what you send sooner, in a chat and from a voice command.",
        zh: "你在对话里发出消息或说出语音指令后，Arc 会更快开始处理。",
      },
      {
        en: "Once your account uses passkeys, the iPhone and iPad app's Settings can add one for that device, so signing in there takes Face ID or Touch ID instead of a QR code scanned with another device.",
        zh: "账号开启 Passkey 后，可以在 iPhone 和 iPad 应用的“设置”里为这台设备添加 Passkey。之后在这台设备上登录，用面容 ID 或触控 ID 验证即可，不用再拿另一台设备扫二维码。",
      },
      {
        en: "When the screen changes under one of Arc's actions on a computer's desktop, Arc looks again and carries on instead of stopping. Each of its actions on a computer also starts sooner.",
        zh: "Arc 在电脑桌面上操作时，如果屏幕刚好变了，会重新看一眼再继续，而不是直接停下。它在电脑上的每一步操作也会更快开始。",
      },
      {
        en: "With the latest Agent, voice commands and Arc open and quit apps and websites directly and do several steps at once. Common ones, such as “Open YouTube” or “Close the tab”, now finish sooner, even when speech recognition misspells the site.",
        zh: "电脑装上最新的 Agent 后，语音指令和 Arc 可以直接打开、退出应用和网站，还能一次做完几步。“打开 YouTube”“关闭标签页”这类常用指令现在完成得更快，语音识别把网站名写错时也能认出来。",
      },
      {
        en: "Voice commands use Arc Credits for what they do.",
        zh: "语音指令按实际执行的操作消耗 Arc Credits。",
      },
      {
        en: "Live Desktop keeps up with your mouse. In full screen, the computer's menu bar and window buttons can be clicked.",
        zh: "实时桌面里的指针会立即跟上鼠标；全屏时可以直接点电脑的菜单栏和窗口按钮。",
      },
      {
        en: "On a Mac several people share, Unlock computer in Live Desktop opens your own screen beside the person at the Mac. It needs Agent 0.9.2 and the Mac's Screen Sharing.",
        zh: "多人共用的 Mac 上有别人在用时，在实时桌面里点“解锁电脑”，会在对方旁边打开你自己的屏幕。需要 Agent 0.9.2，并打开这台 Mac 的“屏幕共享”。",
      },
      {
        en: "When Live Desktop can't show a computer, it says why and what to do next: on Free, that it comes with Pro and Max; otherwise, for example, that the computer is offline or desktop control is off.",
        zh: "实时桌面无法显示某台电脑时，会说明原因和下一步：免费版会说明它包含在 Pro 和 Max 套餐中；其他情况会说明比如电脑离线或没有打开桌面控制。",
      },
      {
        en: "A public status page shows whether each part of RemoteArc is working. A separate monitor checks every minute, and the page keeps the last 90 days.",
        zh: "新增公开状态页，显示 RemoteArc 各项服务是否正常。独立监测每分钟检查一次，并保留过去 90 天的记录。",
      },
      {
        en: "Arc's GPT and Claude models have an effort setting: Low, Medium or High. Higher effort thinks longer and uses more Credits.",
        zh: "Arc 的 GPT 和 Claude 模型可以设置推理程度：低、中或高。推理程度越高，思考越久，消耗的 Credits 也越多。",
      },
      {
        en: "Arc keeps the whole conversation in mind, so a follow-up such as “and the second one?” or “OK” continues where you left off. Earlier messages no longer count toward a new request's own limit, so a long chat does not stop early.",
        zh: "Arc 会记住整段对话：像“那第二个呢？”或“好的”这样的追问会接着之前的话题。早前的消息不再计入每次新请求自己的上限，长对话不会提前停下。",
      },
      {
        en: "When a chat gets very long, Arc summarizes the earlier part, using Arc Credits, and continues from the summary.",
        zh: "对话很长时，Arc 会把较早的部分压缩成摘要（使用 Arc Credits），再接着摘要继续。",
      },
      {
        en: "Arc can stop to ask you a few questions with choices, then carries on with your answers. Answer on the Dashboard, the phone or the desktop app: pick, write your own, or let Arc decide. Your phone gets a notice.",
        zh: "Arc 可以停下来问你几个带选项的问题，拿到回答后接着做。在 Dashboard、手机或桌面 App 都能回答：选一项、自己写，或者让 Arc 决定。手机会收到通知。",
      },
      {
        en: "After each reply, Arc can suggest what you might send next: press Tab, or tap Use suggestion on the phone, to use it. Each suggestion uses a few Arc Credits, and Settings can turn suggestions off.",
        zh: "每次回复后，Arc 可以建议你接下来发送的内容：按 Tab，或在手机上轻点“使用建议”即可使用。每条建议会消耗少量 Arc Credits，可以在设置里关闭。",
      },
      {
        en: "In Settings, choose a sans serif or serif typeface for Arc and, on larger screens, how wide the conversation is.",
        zh: "在设置里可以为 Arc 选择无衬线或衬线字体，大屏幕上还能选择对话的宽度。",
      },
      {
        en: "A ring beside Arc's Send button shows how many Credits you have left.",
        zh: "Arc 发送按钮旁的圆环会显示你还剩多少 Credits。",
      },
      {
        en: "In the phone app, Arc's model and effort are in the message box, and Claude and ChatGPT open from their own rows instead of looking like Arc's models.",
        zh: "手机 App 里，Arc 的模型和推理程度放进了输入框；Claude 和 ChatGPT 改为在单独的一栏里打开，不会再被当成 Arc 的模型。",
      },
      {
        en: "Opening remotearc.app from the phone app asks for Face ID and signs you in, with no passkey step.",
        zh: "从手机 App 打开 remotearc.app 时，验证 Face ID 后直接登录，不再需要 passkey 这一步。",
      },
      {
        en: "Settings → Memory → Expertise: with Software engineer on (the default), Arc and your AI read the project before changing code, run the tests and tell you what they checked.",
        zh: "设置 → 记忆 → 专长：“工程师”默认打开，Arc 和你的 AI 改代码前会先读懂项目，改完运行测试，并告诉你查了什么。",
      },
      {
        en: "A Chrome browser's access is Safe, which reads pages, or Full, which also clicks and fills them in, with no folder to set up.",
        zh: "Chrome 浏览器的权限分为 Safe 和 Full：Safe 读取网页，Full 还能点击和填写，不用设置文件夹。",
      },
      {
        en: "With the terminal on, your AI can check, read and stop the commands it runs in the background, and can start a new one as soon as it stops one.",
        zh: "打开终端后，你的 AI 可以查看、读取和停止它在后台运行的命令，停掉一个后可以马上启动下一个。",
      },
      {
        en: "Your AI knows how long a command may run before it starts it, so it puts long work such as builds in the background. Tool calls start faster.",
        zh: "你的 AI 运行命令前就知道命令最多能跑多久，构建这类长任务会直接放到后台。工具调用启动得更快。",
      },
      {
        en: "Arc no longer misses a message you send while it is finishing a reply.",
        zh: "Arc 快要回复完时你发的新消息，不会再被漏掉。",
      },
      {
        en: "Agent and desktop app releases are now marked LTS or Archived. You're reminded to update only when a new LTS release is out, unless you turn on Every new release in Settings > Devices.",
        zh: "Agent 和桌面 App 的版本现在分为 LTS 和已归档。默认只在有新的 LTS 版本时提醒你更新；在「设置 > 设备」打开「获取每个新版本」后，每个新版本都会提醒。",
      },
      {
        en: "A computer on an archived release, which is no longer supported, is always reminded to update.",
        zh: "运行已归档版本（不再支持）的电脑总会收到更新提醒。",
      },
      {
        en: "The privacy policy and terms are updated.",
        zh: "隐私政策和服务条款已更新。",
      },
      { en: "Security improvements.", zh: "安全性改进。" },
      {
        en: "Routines, Agent Orchestration, Security's requests and the menu's counts update the moment something changes, in every open Dashboard. Expired requests leave as they expire; a computer connecting or disconnecting shows at once.",
        zh: "例行任务、Agent 编排、安全页面的审批和密钥请求，以及菜单上的计数，一有变化就在所有打开的控制台里更新。过期的请求到期即消失，电脑连接或断开也会立即显示。",
      },
      {
        en: "RemoteArc Browser 0.5.0 sets each tab to Off, Read or Click & fill, shows what your AI is doing there, and lets you pause it on a tab or stop it in the whole browser, from the extension or from a bar on the page it is using.",
        zh: "RemoteArc Browser 0.5.0 可以把每个标签页设为“关闭”“只读”或“点击和填写”，显示 AI 正在那里做什么，还能在某个标签页上暂停它，或在整个浏览器里停止它；在扩展里或 AI 正在使用的页面上的提示条里都能操作。",
      },
      {
        en: "In RemoteArc Browser, allow a site for 1 hour, until midnight or always. A timed site ends by itself, and the extension shows the time left and can add an hour.",
        zh: "在 RemoteArc Browser 里允许网站时，可以选 1 小时、到今晚 12 点或一直。限时的网站到时自动收回，扩展里会显示剩余时间，也可以再延长 1 小时。",
      },
      {
        en: "When an AI in a tab you shared needs you to sign in or enter a code, the page shows the step with Done, continue, and your phone and the Dashboard tell you. Mark it done in any of them and the AI carries on.",
        zh: "AI 在你共享的标签页里需要你登录或输入验证码时，网页上会显示这一步和“好了，继续”，手机和 Dashboard 也会提醒你。在任一处标记完成，AI 就会继续。",
      },
      {
        en: "RemoteArc Browser puts a small button on the edge of each tab you shared. Click it to see every step your AI took there in Chrome's side panel, kept only on your computer. Hide it on a site or turn it off in settings.",
        zh: "RemoteArc Browser 会在每个共享的标签页边上放一个小球。点它可以在 Chrome 侧边栏里看到 AI 在这个标签页上的每一步，记录只保存在你的电脑上。可以在某个网站上隐藏它，或在设置里关掉。",
      },
      {
        en: "Right-click any web page and choose Ask Arc about this page: Arc opens with the page attached and reads it from your browser. The same menu can also share the tab with your AI or let it use the site for an hour.",
        zh: "在任意网页上点右键，选“让 Arc 看看这个页面”：Arc 会带着这个页面打开，并从你的浏览器里读它。同一个菜单还能把标签页共享给你的 AI，或允许它使用这个网站 1 小时。",
      },
      {
        en: "Your AI can upload a file from your computer, such as a résumé, into a page in a tab you shared, from folders you allowed for the RemoteArc Agent. RemoteArc Browser can turn uploads off or ask you first, on the page or your phone.",
        zh: "AI 现在可以把电脑上的文件（比如简历）上传到你共享的标签页里的网页，文件只来自你为 RemoteArc Agent 允许的文件夹。在 RemoteArc Browser 里可以关闭上传，或让每次上传先在网页上或手机上问你。",
      },
      {
        en: "On Pro and Max, notifications name the waiting computer and you can approve from the lock screen; a phone can hide those details, and Review to allow then opens the app first. On Free, they say only that something needs you.",
        zh: "Pro 和 Max 的手机通知会写明是哪台电脑在等你，并可以直接在锁屏上批准；每台手机都可以在设置里隐藏这些详情，隐藏后“查看并批准”会先打开 App。免费版的通知只提示有事等你处理。",
      },
      {
        en: "RemoteArc now tells you by notification and email when a new computer is added to your account or someone signs in from a new device, on every plan, and lists it with what needs you for a week or until you confirm it was you.",
        zh: "账户里加入新电脑，或有人从新设备登录时，RemoteArc 现在会通过手机通知和邮件告诉你，所有套餐都有；它会在待你处理的事项里保留一周，或直到你确认“是我”。",
      },
    ],
  },
  {
    version: "2026.12.07",
    date: "2026-12-07",
    title: {
      en: "Routines that report every run, pick up after a restart and ask before acting outside your computer",
      zh: "Routine 每次运行都有报告，重启后接着做，在电脑之外动手前先问你",
    },
    changes: [
      {
        en: "After Arc reads content you did not write, such as mail, a web page or a file, it asks before it sends, changes, deletes, runs a command or schedules anything. A card shows exactly what will run.",
        zh: "Arc 读了不是你写的内容（比如邮件、网页或文件）之后，在发送、修改、删除、运行命令或安排任务之前会先问你，卡片写明将要执行什么。",
      },
      {
        en: "Answer these in the Dashboard or phone app; Slack links to them. Without an answer in 24 hours the run stops and says why. Routines skip such steps and say which.",
        zh: "这类确认可以在 Dashboard 或手机 App 里处理，Slack 会给出链接。24 小时没有回应，任务会停止并说明原因。Routine 会跳过这类步骤，并说明跳过了哪些。",
      },
      {
        en: "Each routine run has a report with every step's output and why it stopped. Set a daily summary or a time limit per run. Three failures of the same kind in a row pause a routine.",
        zh: "Routine 每次运行都有报告，列出每一步的输出和停止原因。可以开启每日摘要或限制单次运行时间。同类问题连续失败三次会暂停 routine。",
      },
      {
        en: "After a restart or reconnect, a routine resumes where it stopped, and never repeats a step that sends, publishes or pays without you.",
        zh: "电脑重启或重新连上后，routine 从停下的地方接着做；会发送、发布或付款的步骤不会自己重做，由你决定。",
      },
      {
        en: "A routine can be kept to chosen folders and made to wait for you, not your AI, before such steps.",
        zh: "Routine 可以限定只在指定文件夹里运行，并在这类步骤前等你本人确认，你的 AI 不能替你确认。",
      },
      {
        en: "Your AI can change a routine's steps with your approval. Each change is saved as a version, and you can put an earlier one back.",
        zh: "经你同意，你的 AI 可以修改 routine 的步骤。每次修改都会存成一个版本，可以随时换回之前的版本。",
      },
      {
        en: "A routine saved from your AI posts each run's result to its own Arc conversation.",
        zh: "从 AI 保存的 routine，每次运行的结果会发到它自己的 Arc 对话里。",
      },
      {
        en: "Live Desktop plays the screen as smooth video where the computer can encode it, and falls back to pictures on a weak connection.",
        zh: "实时桌面在电脑支持视频编码时以流畅视频播放屏幕，网络不好时自动换回图片。",
      },
      {
        en: "Live Desktop shows a locked Mac's lock screen and can lock, unlock, restart or shut it down. Your password is encrypted for that Mac alone; RemoteArc and your AI never see it.",
        zh: "实时桌面可以显示锁屏的 Mac，并能锁定、解锁、重启或关闭它。密码只加密交给这台 Mac，RemoteArc 和你的 AI 都看不到。",
      },
      {
        en: "Set a Mac up once and, after a restart, it comes back at its login window in Live Desktop so you can sign in.",
        zh: "Mac 设置一次后，重启时会停在登录窗口并显示在实时桌面里，你可以直接登录。",
      },
      {
        en: "Live Desktop can restart or shut down Windows and Linux computers too.",
        zh: "实时桌面现在也能重启或关闭 Windows 和 Linux 电脑。",
      },
      {
        en: "Your AI can lock your Mac and ask you to unlock it: you enter the password on its request in the Dashboard or phone app, and it never sees it.",
        zh: "你的 AI 可以锁定你的 Mac，也可以请你帮它解锁：在 Dashboard 或手机 App 里它发来的请求上输入密码即可，AI 看不到密码。",
      },
      {
        en: "On a phone, pinch to zoom Live Desktop, or use Trackpad mode to move the pointer.",
        zh: "在手机上可以双指缩放实时桌面，也可以用“触控板模式”移动指针。",
      },
      {
        en: "In Agent Orchestration, a project is one conversation: a coordinator splits your request into threads on the AIs and computers you allow and reports what is done, failed or needs you.",
        zh: "在 Agent 编排里，项目就是一段对话：协调智能体把你的需求拆成线程，派给你允许的 AI 和电脑，并汇报哪些完成了、失败了或需要你。",
      },
      {
        en: "The coordinator can stop threads and passes your corrections to the thread that did the work. Threads work in folders that are not Git repositories.",
        zh: "协调智能体可以停止线程，并把你的更正转给做这件事的线程。线程也能在不是 Git 仓库的文件夹里工作。",
      },
      {
        en: "A project's Overview groups threads by what needs you, is ready for review or is working, beside their pull requests, branches and scheduled messages.",
        zh: "项目概览把线程按“需要你 / 待审阅 / 工作中”分组，旁边是它们的 PR、分支和定时消息。",
      },
      {
        en: "Agent Orchestration keeps checking online computers when others go offline, and checks a computer again as soon as it reconnects.",
        zh: "部分电脑离线时，Agent 编排仍会检查在线的电脑；电脑重新连上后会马上再检查。",
      },
      {
        en: "Agents launched together send one Slack or webhook notice when the last finishes. One waiting for your approval still tells you at once.",
        zh: "一起启动的 Agent 在最后一个结束时只发一条 Slack 或 webhook 通知；等你批准的 Agent 仍会马上通知你。",
      },
      {
        en: "Apps adds 20 services you connect with your own API key, including GitLab, Netlify, Figma, ClickUp, Todoist, Discord, Mailchimp, Stripe and Hugging Face. Keys are encrypted and deleted on disconnect.",
        zh: "Apps 新增 20 个用你自己的 API 密钥连接的服务，包括 GitLab、Netlify、Figma、ClickUp、Todoist、Discord、Mailchimp、Stripe 和 Hugging Face。密钥加密保存，断开即删除。",
      },
      {
        en: "Arc shows the model's thought process, when the model shares one, folded under each step.",
        zh: "Arc 会显示模型的思考过程（模型提供时），折叠在每一步下面。",
      },
      {
        en: "Arc offers GPT-6.3 Astra in place of GPT-6.2 Astra, for the same Credits.",
        zh: "Arc 用 GPT-6.3 Astra 取代 GPT-6.2 Astra，消耗的 Credits 不变。",
      },
      {
        en: "When your AI asks for an API key or other secret, the request waits with your approvals in the Dashboard, phone and desktop app, and your phone gets a notice.",
        zh: "AI 向你要 API 密钥等机密时，请求会和其他审批一起出现在 Dashboard、手机和桌面 App 里，手机也会收到通知。",
      },
      {
        en: "You can remember a secret on a computer, encrypted to that computer's own key so RemoteArc cannot read it. Next time, one Allow is enough. Security lists them, and you can forget any.",
        zh: "密钥可以记在某台电脑上，用这台电脑自己的密钥加密，RemoteArc 读不到。下次只需点一下“允许”。安全页会列出记住的密钥，随时可以删除。",
      },
      {
        en: "The Security page opens with whether your AI has access and what waits for you, and Recent access says who did what: an AI app, Arc, a routine or you.",
        zh: "安全页一打开就能看到 AI 能否访问、有哪些事在等你；“最近访问”写明是谁做的：AI 应用、Arc、routine 还是你自己。",
      },
      {
        en: "Add up to 10 passkeys and sign in with any of them.",
        zh: "最多可以添加 10 个 Passkey，用哪个登录都行。",
      },
      {
        en: "Your phone tells you whenever something waits for you: a browser task step, a routine's decision, Arc's OK, a coding agent or a project's question. The Dashboard menu shows how many wait.",
        zh: "只要有事等你处理，手机都会通知你：浏览器任务、routine 的决定、Arc 的确认、编程 Agent 或项目的提问。Dashboard 菜单会显示有几件在等你。",
      },
      {
        en: "RemoteArc Browser 0.4.6 reconnects after a lost connection and skips expired actions.",
        zh: "RemoteArc Browser 0.4.6 断线后会自动重连，并跳过已过期的操作。",
      },
      {
        en: "The install command is now npx remotearc@latest. Commands with remotelink keep working.",
        zh: "安装命令改为 npx remotearc@latest，原来带 remotelink 的命令仍然可用。",
      },
      { en: "Security improvements.", zh: "安全性改进。" },
    ],
  },
  {
    version: "2026.11.30",
    date: "2026-11-30",
    title: {
      en: "Live Desktop, and the iPhone app on the App Store",
      zh: "实时桌面，iPhone 应用上架 App Store",
    },
    changes: [
      {
        en: "Live Desktop, a remote desktop for your computers on Pro and Max: watch a screen from the Dashboard or the phone app, pause the AI, or use the mouse and keyboard yourself.",
        zh: "实时桌面，你电脑的远程桌面（Pro 和 Max）：在 Dashboard 或手机 App 里查看电脑屏幕，可以暂停 AI，也可以自己用鼠标和键盘。",
      },
      {
        en: "RemoteArc for iPhone and iPad is on the App Store. It alerts you when an agent awaits approval, and answering no longer needs Face ID.",
        zh: "RemoteArc 的 iPhone 和 iPad 应用已在 App Store 上架。Agent 等你批准时会发通知，在 App 里回答不再需要 Face ID。",
      },
      {
        en: "Share a computer with another account: view only, edit files, or edit and run commands. Their AI can then use it, and its calls count toward both accounts.",
        zh: "可以把电脑共享给另一个账户，选择只读、读写文件或读写加终端。对方接受后，对方的 AI 就能使用这台电脑，调用同时计入双方额度。",
      },
      {
        en: "Agent Orchestration: messages to a group wait for busy agents; groups go in projects; pin, archive or delete agents; Settings sets defaults for new agents, drafts and merging.",
        zh: "Agent 编排：发给群组的消息会等忙碌的 Agent 做完这一步再送达；群组可以放进项目；可以置顶、归档或删除 Agent；设置里可以设定新 Agent、草稿 PR 和合并方式的默认值。",
      },
      {
        en: "Each AI connection shows a short code your AI repeats when asked which it is. Connect a new AI adds Antigravity. A computer's page shows its disks, battery and system.",
        zh: "每条 AI 连接都有一个短识别码，问 AI“你是哪条连接”，它会回答同一个码。“连接新的 AI”新增 Antigravity。每台电脑的页面会显示磁盘、电池和系统。",
      },
      {
        en: "Your AI can move files of up to 50 GiB onto and between your computers. Agents take attachments up to 90 MB and Arc documents up to 20 MB. Free includes 1 GB of transfer a month.",
        zh: "AI 可以把最大 50 GiB 的文件传到你的电脑上，或在电脑之间传输。发给 Agent 的附件最大 90 MB，给 Arc 的文档最大 20 MB。Free 每月包含 1 GB 传输额度。",
      },
      {
        en: "The Overview, also the phone app's first tab, lists what needs you first, with one button each.",
        zh: "概览（也是手机 App 的首页）把需要你处理的事排在最前，每项一个按钮。",
      },
      {
        en: "In mainland China, pay for Pro or Max once with Alipay, for a month or a year.",
        zh: "在中国大陆，可以用支付宝一次性购买 Pro 或 Max，1 个月或 1 年，不自动续费。",
      },
    ],
  },
  {
    version: "2026.11.29",
    date: "2026-11-29",
    title: {
      en: "AI connections, Antigravity agents and agent groups",
      zh: "AI 连接、Antigravity Agent 和 Agent 分组",
    },
    changes: [
      {
        en: "Pro and Max can add computers beyond their plan, each billed monthly, from Devices or Settings → Plan & usage.",
        zh: "Pro 和 Max 可以在套餐之外加电脑，每台按月计费，在“设备”或“设置 → 套餐与用量”里添加。",
      },
      {
        en: "When your computers are full, pairing offers the next step: Pro for Free accounts, more computers for Pro and Max.",
        zh: "电脑数量已满时，配对页会给出下一步：Free 账号升级 Pro，Pro 和 Max 直接加电脑。",
      },
      {
        en: "Invite friends from Settings: once a friend who signed up through your link connects a computer and their AI uses it, you both get 5,000 extra calls that month.",
        zh: "在“设置 → 邀请好友”里邀请好友：好友通过你的链接注册、连上电脑并让 AI 用过一次后，你们当月各多得 5,000 次调用。",
      },
      {
        en: "AI connections: name each connected AI, choose which computers it may use, and see when and where it was last used. Unused ones fold away after 30 days.",
        zh: "AI 连接：给每个 AI 起名字，选择它能用哪些电脑，查看它最近一次在何时、哪台电脑上使用。30 天没用过的连接会收起。",
      },
      {
        en: "When you connect an AI, the consent page shows which AI is asking and lets you choose its computers.",
        zh: "连接 AI 时，授权页会显示是哪个 AI 在请求，并可以选择它能用的电脑。",
      },
      {
        en: "Agent Orchestration runs Antigravity beside Claude Code and Codex, on your own Google AI subscription. Gemini CLI is not offered for new agents for now.",
        zh: "Agent 编排新增 Antigravity，与 Claude Code、Codex 并列，使用你自己的 Google AI 订阅。新 Agent 暂不提供 Gemini CLI。",
      },
      {
        en: "Claude Code and Antigravity agents start in Auto: they carry on without asking at each step, and the agent's own safety checks hold back risky ones.",
        zh: "Claude Code 和 Antigravity Agent 默认使用 Auto 模式：不再每一步都询问，由 Agent 自己的安全检查拦下有风险的操作。",
      },
      {
        en: "Agents started together form a group: one message reaches all of them, and they can message each other. Max starts up to ten agents in one launch; Pro starts up to five.",
        zh: "一起启动的 Agent 组成一组：一条消息发给全组，它们之间也能互相发消息。Max 一次最多启动 10 个 Agent，Pro 最多 5 个。",
      },
      {
        en: "Sign in to more than one Claude Code or Codex account on a computer, and choose which one new agents use. Sign-ins stay on that computer.",
        zh: "一台电脑上可以登录多个 Claude Code 或 Codex 账号，并选择新 Agent 用哪一个。登录信息只保存在那台电脑上。",
      },
      {
        en: "Send photos, files, Skills and other agents along with a message to an agent, or type while it works and the message goes out when its step ends.",
        zh: "给 Agent 发消息时可以附上照片、文件、Skill 和其他 Agent；Agent 工作时也能输入，消息会在这一步结束后发出。",
      },
      {
        en: "Each computer shows its own Claude Code and Codex usage.",
        zh: "每台电脑会显示自己的 Claude Code 和 Codex 用量。",
      },
      {
        en: "On Windows, Codex agents also run with the Codex desktop app's own Codex.",
        zh: "在 Windows 上，Codex Agent 也可以直接使用 Codex 桌面应用自带的 Codex。",
      },
      {
        en: "Continue a Claude Code or Codex session started on a computer from the Dashboard or the phone, or hand it to another agent, which reads the conversation first.",
        zh: "在电脑上开始的 Claude Code 或 Codex 会话，可以在 Dashboard 或手机上继续，也可以交给另一个 Agent，它会先读之前的对话。",
      },
      {
        en: "Codex agents work in folders that are not Git repositories. Codex installs from the Dashboard on a computer without Node.js.",
        zh: "Codex Agent 也能在不是 Git 仓库的文件夹里工作。没有 Node.js 的电脑也能从 Dashboard 安装 Codex。",
      },
      {
        en: "Claude Code agents stay out of the folders a computer protects.",
        zh: "Claude Code Agent 不会进入电脑设置为受保护的文件夹。",
      },
      {
        en: "Move large files onto a computer, and from one computer to another.",
        zh: "可以把大文件传到电脑上，也可以在电脑之间传输。",
      },
      {
        en: "When you pair a computer, each permission has its own switch, all on to start. Reading files stays on; file editing and the terminal can be turned off.",
        zh: "配对电脑时，每项权限都有自己的开关，默认全部开启。读取文件始终开启；编辑文件和终端可以关闭。",
      },
      {
        en: "Sign in with Apple, beside Google and email.",
        zh: "新增通过 Apple 登录，与 Google 和邮箱登录并列。",
      },
      {
        en: "Dark mode has four depths to choose from in Settings → Appearance.",
        zh: "深色模式可以在“设置 → 外观”里从四种深度中选择。",
      },
      {
        en: "Free is 10,000 calls a month, with no separate limit on writes. From December 1, once they are used up, calls pause until the monthly reset; start the Pro trial or upgrade to keep going.",
        zh: "Free 每月 10,000 次调用，不再单独限制写入次数。从 12 月 1 日起，用完后调用会暂停到月度重置；想继续使用可以开始 Pro 试用或升级。",
      },
      { en: "Security and reliability improvements.", zh: "安全性和稳定性改进。" },
    ],
  },
];

/** Where a release is on the website's /releases page. */
export const cloudReleaseAnchor = (version: string) => "cloud-" + version.replaceAll(".", "-");
