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
// - No ".2" releases, at least 7 days apart. Every change that reaches
//   production in those 7 days goes in, however many lines that makes.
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
    version: "2026.12.14",
    date: "2026-12-14",
    title: {
      en: "Tell Live Desktop what to do, and watch the AI do it",
      zh: "在实时桌面里说出要做的事，看着 AI 完成",
    },
    changes: [
      {
        en: "Voice commands in Live Desktop, on the Dashboard and in the phone app: tap the microphone and say what to do on that computer, such as “Minimize Safari”, then watch the AI do it.",
        zh: "实时桌面支持语音指令（Dashboard 和手机 App）：点麦克风，说出要在这台电脑上做什么，比如“把 Safari 缩小”，然后看着 AI 去做。",
      },
      {
        en: "What you said shows for two seconds to cancel or correct, or type it instead. Speak again to change it, or stop it any time. It uses Arc Credits for what it does and asks before sending, buying, deleting or posting.",
        zh: "识别出的话先显示两秒，可以取消或修改，也可以直接打字。执行中再说一句就能改指令，也随时可以停下。按实际用量扣 Arc Credits；发送、购买、删除或发布之前，仍会先问你。",
      },
      {
        en: "Opening Live Desktop on a Mac that is waking from its screen saver shows the screen loading, then the picture, instead of saying for a moment that the computer is locked.",
        zh: "在刚从屏幕保护程序唤醒的 Mac 上打开实时桌面时，会先显示正在加载，然后出现画面，不会再短暂地提示电脑已锁定。",
      },
      {
        en: "When you use a computer in Live Desktop, your pointer follows your mouse at once. In full screen the status is a small dot and the delay in a corner, and the top edge stays the computer's, so its menu bar and window buttons can be clicked.",
        zh: "在实时桌面里使用电脑时，指针会立即跟上鼠标。全屏时，状态变成角落里的小圆点和延迟；屏幕顶部留给电脑，菜单栏和窗口按钮可以直接点。",
      },
      { en: "Security improvements.", zh: "安全性改进。" },
      {
        en: "Arc can pick up a new request that arrives while it is finishing a reply. Agent progress keeps updating when a computer is slow to respond.",
        zh: "Arc 在回复即将结束时收到的新请求也能接着处理。电脑响应慢时，智能体进度也会继续更新。",
      },
      {
        en: "In Arc's model menu on the Dashboard and phone app, a GPT or Claude model now has an effort: Low, Medium or High. Higher effort thinks longer and uses more Credits; each token's price is unchanged. Paid-plan models say Pro / Max.",
        zh: "在 Dashboard 和手机 App 的 Arc 模型菜单里，GPT 和 Claude 模型可以设置推理程度：低、中或高。推理程度越高，思考越久，消耗的 Credits 也越多；每个 token 的价格不变。需要付费套餐的模型标注为 Pro / Max。",
      },
      {
        en: "In the phone app, Arc's model and effort sit in the message box beside “+”. Claude and ChatGPT open from rows of their own, so they no longer look like Arc's models. The four suggested questions take two rows on a phone and one on an iPad.",
        zh: "手机 App 里，Arc 的模型和推理程度放进了输入框、“+”旁边。Claude 和 ChatGPT 改为在单独的一栏里打开，不会再被当成 Arc 的模型。四个推荐问题在手机上排成两行，在 iPad 上排成一行。",
      },
      {
        en: "The line under Arc's message box no longer repeats what the trial bar above it says about cards and payment.",
        zh: "Arc 消息框下方的提示不再重复上方试用栏里关于银行卡和付款的说明。",
      },
      {
        en: "When Claude Code sends its final reply as it exits, Agent Orchestration checks your Git changes only once.",
        zh: "Claude Code 发出最后一条回复后立即退出时，Agent 编排只会读取一次 Git 变更摘要。",
      },
      {
        en: "When your AI stops a command running in the background, such as a dev server, it can start the next one right away instead of being asked to wait.",
        zh: "你的 AI 停掉一个在后台运行的命令（比如开发服务器）后，可以马上启动下一个，不用再等。",
      },
      {
        en: "Wherever terminal commands are on, your AI can also check, read and stop the commands it runs in the background, including on a computer where you turned the terminal on while pairing. Devices no longer shows separate switches for them.",
        zh: "只要电脑打开了终端命令，你的 AI 就能查看、读取和停止它在后台运行的命令，配对时打开终端的电脑也一样。“设备”里不再为这几项单独显示开关。",
      },
      {
        en: "Your AI sees how long a command may run before it starts one, so it can put longer work, such as a build, in the background the first time.",
        zh: "你的 AI 运行命令前就能看到命令最多能运行多久，构建这类较长的工作第一次就能放到后台。",
      },
      {
        en: "Tool calls from your AI start faster: the checks before each call finish sooner, and what is allowed and counted stays the same.",
        zh: "你的 AI 调用工具时开始得更快：每次调用前的检查完成得更快，允许什么、怎么计数都和以前一样。",
      },
      {
        en: "On a Mac several people share, when someone else is at its screen, Unlock computer in Live Desktop opens your own screen beside theirs with your password. It needs Agent 0.9.2 and the Mac's Screen Sharing.",
        zh: "多人共用的 Mac 上有其他人登录在屏幕上时，在 Dashboard 或手机 App 的实时桌面里点“解锁电脑”并输入你的密码，就会在对方旁边打开你自己的屏幕。需要 Agent 0.9.2，并打开这台 Mac 的“屏幕共享”。",
      },
      {
        en: "Settings → Memory has a new Expertise section. With Software engineer on, Arc and AI connections such as ChatGPT read the project before changing your code, run the tests and tell you what they checked. It starts on.",
        zh: "设置 → 记忆里新增“专长”。“工程师”默认打开：Arc 和 ChatGPT 等 AI 连接改你的代码前会先读懂项目，改完运行测试，并告诉你查了什么。",
      },
      {
        en: "While a Dashboard page or panel loads, the RemoteArc arc draws itself from one end to the other instead of showing “Loading…” text. Screen readers still say what is loading, and with Reduce Motion on it shows the whole mark, still.",
        zh: "Dashboard 的页面或面板加载时，RemoteArc 的弧桥会从一端画到另一端，不再显示“加载中…”文字。读屏软件仍会读出正在加载什么；开启“减少动态效果”后显示完整、静止的标志。",
      },
      {
        en: "On the website's home page, the RemoteArc mark at the top of the arc stays still: as each example request passes through it, a light runs across it and it glows, then the request carries on to its app or computer.",
        zh: "官网首页弧线顶部的 RemoteArc 标志不再跳动：每个示例请求经过时，一道光从它身上流过、标志亮起，请求再继续去往对应的应用或电脑。",
      },
      {
        en: "One soft band of light sweeps behind the headline on the home page. It stays still when you turn on Reduce Motion.",
        zh: "首页标题背后有一道连贯的柔光缓缓流动。开启“减少动态效果”后，背景会保持静止。",
      },
      {
        en: "Emails, sign-in pages and what your AI reads about RemoteArc's tools now write the name as one word, RemoteArc.",
        zh: "邮件、登录页和你的 AI 读到的工具说明里，名字统一写成一个词：RemoteArc。",
      },
      {
        en: "A Chrome browser's access is now Safe, which reads pages, or Full, which also clicks and fills them in, with no folder to set up. Developer or Full on a computer with no trusted folder asks you to choose one, then turns on.",
        zh: "Chrome 浏览器的权限现在分为 Safe 和 Full：Safe 读取网页，Full 还能点击和填写，不用设置文件夹。为还没有可信文件夹的电脑选择 Developer 或 Full 时，会先请你选一个文件夹，添加后自动开启。",
      },
      {
        en: "The website now says plainly what each plan includes, what pairing turns on, when Credits expire, what we store and where each feature works, including Live Desktop on a locked Mac.",
        zh: "官网现在讲清楚每个套餐包含什么、配对时默认开启哪些权限、Credits 何时到期、我们保存哪些内容，以及各功能在哪里可用，包括锁屏 Mac 上的实时桌面。",
      },
      {
        en: "Pricing now shows that Free includes one Arc task to try, who can start a trial and how to cancel. The privacy policy and terms are updated: every service provider, deleting your account from the phone app, and what Pro and Max include.",
        zh: "定价页现在写明 Free 可免费试用 1 次 Arc 任务、谁可以开始试用以及如何取消。隐私政策和服务条款已更新：列出全部服务商、说明可在手机 App 中删除账户，以及 Pro 和 Max 包含的内容。",
      },
      {
        en: "When your phone app is too old to open a notice, such as a request for a password, the notice says to update RemoteArc or answer in the Dashboard, instead of opening nothing when tapped.",
        zh: "手机上的 App 版本太旧、打不开某条通知（比如向你索取密码的请求）时，通知会提示你更新 RemoteArc 或在 Dashboard 中处理，不再点开后什么都没有。",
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
        en: "After Arc reads mail, a web page, a file or App data you did not write, it asks before it sends, changes, deletes, runs a command, schedules or hands off work. A card shows exactly what will run, and nothing runs unless you allow it.",
        zh: "Arc 读取了不是你写的内容（比如邮件、网页、文件或应用数据）之后，在发送、修改、删除、运行命令、安排工作或把工作交出去之前，会先问你。卡片写明将要执行的具体内容，你允许后才会执行。",
      },
      {
        en: "Answer in the Dashboard or phone app. Slack links to the card. After 24 hours without a decision, the run stops, says why, and frees a chat slot. Routines and agents skip steps that need approval and say which ones.",
        zh: "这些卡片可以在 Dashboard 或手机 App 里确认，Slack 里的 Arc 会给出链接。24 小时未确认，任务就会停止并说明原因，给新对话腾出名额。Routine 和智能体运行时没人可问，遇到这类步骤会跳过，并说明跳过了哪些。",
      },
      {
        en: "Reports show each step's output, stops and repairs. Set a daily summary or a run time limit. Three same-kind failures in a row pause a routine. A pending decision names its step; on timeout the report says if it skipped or cleaned up.",
        zh: "运行报告列出每一步的结果和输出、停止原因和修复情况。设置里可开启每日摘要，也可限制单次运行时间。同类问题连续失败三次会暂停 routine。等待你决定时会标明步骤，超时可跳过或先清理再跳过，报告会记录处理结果。",
      },
      {
        en: "Your AI can change a routine's steps once you approve them. Each change is saved as a version that says what changed and who changed it, and the routine's page can put an earlier version back.",
        zh: "经你同意后，你的 AI 可以修改 routine 的步骤。每次修改都存成一个版本，写明改了什么、由谁改的；在 routine 页面可以随时换回之前的版本。",
      },
      {
        en: "Agent Orchestration keeps checking work on online computers even when other computers go offline, and checks a computer's tasks again as soon as it reconnects. A task's update time now tracks progress from the agent.",
        zh: "部分电脑离线时，Agent 编排仍会检查其他在线电脑的任务；电脑重新连上后，会马上再检查它上面的任务。任务更新时间也会跟随 Agent 的实际进展。",
      },
      {
        en: "When the Agent reports a missing process, your AI can tell expired output, an Agent restart and a job with no recorded exit apart. If the Agent never saw a routine's command finish, the routine waits for you instead of running it again.",
        zh: "Agent 找不到进程时，AI 可以区分输出已过期、Agent 已重启和未记录到进程退出。如果 Agent 没看到例行任务的命令结束，例行任务会等你决定，不会自己再跑一遍。",
      },
      {
        en: "After a restart or reconnect, a routine resumes where it stopped, never repeating a step that sends, publishes or pays without you. It can stay in chosen folders and wait for you, not your AI, to approve such steps in the Dashboard.",
        zh: "电脑重启或重新连上后，routine 从停下的地方接着做；会发送、发布或付款的步骤不会自己重做，由你决定。Routine 还可以只在你指定的文件夹里运行，并在这类步骤前等你在 Dashboard 里确认，你的 AI 不能替你确认。",
      },
      {
        en: "When your plan does not include something you asked for, your AI is told what you can still do, in English and Chinese, and Arc in Slack and the Dashboard point to Pro, Max and the Pro trial instead of the older Arc trial.",
        zh: "当你的套餐不包含所请求的功能时，你的 AI 会收到中英文说明，告诉你还能做什么；Slack 里的 Arc 和 Dashboard 也不再提旧的 Arc 试用，改为指向 Pro、Max 和 Pro 试用。",
      },
      {
        en: "RemoteArc Browser 0.4.6 shows the RemoteArc logo in the popup and site requests, reconnects after a lost connection and skips expired actions.",
        zh: "RemoteArc Browser 0.4.6 在弹窗和网站授权页显示 RemoteArc 标志，断线后会自动重连，并跳过已过期的操作。",
      },
      {
        en: "A new Remote desktop page presents Live Desktop. Plan cards show Free runs one background command at a time, Pro and Max run at full speed with remote desktop, and home page cards open checkout.",
        zh: "官网新增“远程桌面”介绍页，介绍实时桌面。套餐卡片写明：Free 同一时间只能运行 1 个后台命令，Pro 和 Max 全速运行，并包含 Computer Use 和远程桌面；首页的套餐卡片可以直接开通，不用先跳到价格页。",
      },
      {
        en: "When a computer or browser goes quiet, your AI can tell whether a request was never sent or the result is still unknown.",
        zh: "电脑或浏览器长时间没有响应时，AI 能区分请求尚未发出和已发出但结果未知这两种情况。",
      },
      {
        en: "The end of the home page is shorter and no longer repeats the install command. Large headlines on the home and Arc pages stay on one line when there is room.",
        zh: "首页末尾更短，不再重复安装命令；首页和 Arc 页的大标题放得下时只占一行。",
      },
      {
        en: "Every website page now ends with the RemoteArc name across the footer, under the brand arc, which draws itself as you reach it. Releases shows each cloud release by the days it covers.",
        zh: "官网每一页的页脚末尾新增横跨整行的 RemoteArc 大字和品牌弧线，滚动到页脚时弧线会自己画出来。“版本历史”页上的云服务版本改为显示它涵盖的日期范围。",
      },
      {
        en: "Website headings follow one set of sizes, and pages drop the small labels above each section. The website now uses the Dashboard's neutral greys, with sky blue as its one accent. On Pricing, the table lines up with the plan cards.",
        zh: "官网各页的标题字号统一，去掉了每个区块上方的小标签。官网配色改用和 Dashboard 相同的中性灰，天蓝是唯一的强调色。价格页的对比表和套餐卡片左右对齐，每个套餐的按钮都清楚可点。",
      },
      {
        en: "The website, the Dashboard and the docs now write the name as one word: RemoteArc, including the copyright line.",
        zh: "官网、Dashboard 和文档里的品牌名统一写成一个词：RemoteArc，版权行也一样。",
      },
      {
        en: "Use cases are easier to browse: pick who you are to see yours, see real results with what was asked, what the AI found and what it changed, and browse every use case by kind of work. Each links back to its group and suggests three more.",
        zh: "使用场景页更好浏览：选一个身份就只看相关场景；真实结果写明问了什么、AI 查到了什么、动了什么；全部场景按工作类型分组。每个场景页都能回到所在分组，并推荐三个同类场景。",
      },
      {
        en: "On the home page, the first capability tab is now simply Computer use. The headline is plain white, trust center links sit under the install command, plans come just before common questions, and the phone install box fits the screen.",
        zh: "首页的第一个能力标签现在就叫 Computer Use。标题改为纯白；信任中心链接移到安装命令下方；套餐移到常见问题之前；手机上的安装框不再超出屏幕。",
      },
      {
        en: "The home page and a new guide explain how an AI that runs in the cloud, such as Claude Code on the web or Codex, uses your own computers. A new use case fixes code from your phone and tests it on your Mac.",
        zh: "首页和新指南介绍了在云端运行的 AI（比如 Claude Code 网页版或 Codex）如何使用你自己的电脑；新增的用例演示在手机上让 AI 改代码，再到你自己的 Mac 上测试。",
      },
      {
        en: "Example requests on the use cases pages ask your AI to use RemoteArc on your computer instead of naming made-up computers, so you can paste them as they are.",
        zh: "使用场景页面里的示例请求都以“用 RemoteArc 在我的电脑上”开头，不再写死示例电脑名，复制后可以直接发给你的 AI。",
      },
      {
        en: "Live Desktop plays the screen as smooth video in the Dashboard and the phone app, where the computer can encode it, and goes back to pictures when the connection cannot carry video.",
        zh: "实时桌面在 Dashboard 和手机 App 里以流畅的视频播放电脑屏幕（电脑支持视频编码时）；网络撑不住视频时自动换回图片。",
      },
      {
        en: "Live Desktop in the Dashboard and phone app shows a locked Mac's lock screen, and icons lock, unlock, restart or shut down the Mac. Your password is encrypted for the Mac alone, unseen by RemoteArc or your AI. Others' sessions stay hidden.",
        zh: "Mac 锁屏时，Dashboard 和手机 App 的实时桌面都会显示它的锁屏界面；工具栏里的图标可以锁定、解锁、重启或关闭这台 Mac。密码在你的浏览器或手机上加密，只交给这台 Mac，RemoteArc 和你的 AI 都看不到。屏幕上是其他人的会话时，不显示任何画面。",
      },
      {
        en: "Set up a Mac once, from the Restart card in Live Desktop or on the Mac, and after a restart it comes back at its login window in Live Desktop, where you sign in. Each person who shares the Mac can. Your AI never sees the password.",
        zh: "在实时桌面的“重启”卡片里或在 Mac 上设置一次后，Mac 重启后会停在登录窗口并显示在实时桌面里，你可以直接在那里登录。共用这台 Mac 的每个人都可以这样设置。你的 AI 看不到密码。",
      },
      {
        en: "Live Desktop restarts or shuts down Windows and Linux computers too: confirm on Windows, enter your password on Linux. Restart warns if it would stay offline. A computer's switch for your AI is now named “Allow AI to shut down and restart”.",
        zh: "实时桌面现在也能重启或关闭 Windows 和 Linux 电脑：Windows 上只需确认，Linux 上要输入密码。如果重启后要等有人登录才会上线，“重启”会先说清楚。电脑设置里给 AI 的开关改名为“允许 AI 关机和重启”，不影响你自己在实时桌面里重启。",
      },
      {
        en: "Your AI can lock your Mac and ask you to unlock it: enter the password on its request in the Dashboard or phone app. It never sees it, and each entry is one try. Remember it on that Mac, and later unlocks need one Allow.",
        zh: "你的 AI 可以锁定你的 Mac，也可以请你帮它解锁：在 Dashboard 或手机 App 里它发来的请求上输入密码即可。AI 看不到密码，每次输入只能试一次。在那台 Mac 上记住密码后，之后每次解锁只需点一下“允许”。",
      },
      {
        en: "Live Desktop gives the picture room: full screen floats controls on frosted glass that fade when unused; cards open as a dialog in the Dashboard or a bottom sheet on the phone, so it stays put. On a phone, pinch to zoom or use Trackpad.",
        zh: "实时桌面把空间留给电脑画面：全屏时控制按钮浮在毛玻璃上，不用时自动隐去；解锁、重启、关机和粘贴文字在 Dashboard 里以对话框打开，在手机上从底部弹出，画面不会被挤开，手机上的画面也放到了最上面。在手机上可以双指捏合放大，也可以打开“触控板模式”移动指针。",
      },
      {
        en: "Arc in the Dashboard shows the model's thought process when the model shares one: a folded summary under each step and above the answer, opened with a click.",
        zh: "Dashboard 里的 Arc 会显示模型的思考过程（模型提供时）：每一步下面和回答上方各有一段折叠的思考摘要，点开即可查看。",
      },
      {
        en: "Arc offers GPT-6.3 Astra in place of GPT-6.2 Astra, for the same Credits. Chats, Slack settings and team members set to GPT-6.2 Astra now run on GPT-6.3 Astra.",
        zh: "Arc 的模型列表里，GPT-6.3 Astra 取代了 GPT-6.2 Astra，消耗的 Credits 不变。之前选了 GPT-6.2 Astra 的对话、Slack 设置和团队成员，现在都改用 GPT-6.3 Astra。",
      },
      {
        en: "A new Arc chat offers four questions that send with one click: check your computers, what Arc can do for you, which apps are connected, and free disk space. They replace example tasks that only filled in the box.",
        zh: "Arc 新对话里有四个点一下就发送的问题：查看电脑状态、Arc 能帮你做什么、连接了哪些应用、磁盘还剩多少空间。它们取代了原来只把文字填进输入框的四个示例任务。",
      },
      {
        en: "Install commands on the website and in the Dashboard start the Agent with npx remotearc@latest. Commands with remotelink keep working.",
        zh: "官网和 Dashboard 里的安装命令改为用 npx remotearc@latest 启动 Agent，原来带 remotelink 的命令也照样能用。",
      },
      {
        en: "In a message to Arc or an agent, Add a place puts the cursor in the address field, so you can type the place straight away.",
        zh: "给 Arc 或 Agent 写消息时，点“添加地点”后光标直接在地址框里，可以马上输入地点。",
      },
      {
        en: "A routine saved from your AI posts each run's result to its own Arc conversation, and the routine's page opens that conversation.",
        zh: "从 AI 保存的 routine 每次运行后，会把结果发到它自己的 Arc 对话里，在 routine 页面可以直接打开这个对话。",
      },
      {
        en: "In Agent Orchestration, a project is now one conversation: a coordinator splits your request into threads on the AIs and computers you allow, says why each AI, and reports what is done, failed or needs you. Projects can have instructions.",
        zh: "在 Agent 编排里，项目现在就是一段对话：跑在你电脑上的 coordinator 把你的需求拆成线程，派给你允许的 AI（可以在这台电脑，也可以在你的另一台电脑），写明为什么用这个 AI，并在完成、失败或需要你时汇报。项目还可以写说明，每个 Agent 都会读到。",
      },
      {
        en: "Project threads no longer fail on Git: outside a repository's commit they work in the folder itself, and one that could not start begins with your next message. In a folder of repositories, each thread works in the right one.",
        zh: "项目线程不再因为 Git 而失败：文件夹不是 Git 仓库，或不在所属仓库的提交里时，线程直接在文件夹里工作；没能启动的线程，发一条消息就会重新开始。文件夹里有其他仓库时，coordinator 会让线程在对应的仓库里工作。",
      },
      {
        en: "The coordinator can stop threads and sends your corrections to the thread that did the work. Changing settings keeps the conversation. The message box takes files, skills and agents, and AIs and computers show their logos.",
        zh: "Coordinator 现在可以停止自己开的线程；你的更正和回答会转给之前做这件事的线程，不会重头再来。修改项目设置后，之前的对话仍然保留。项目输入框可以添加文件、技能和其他 Agent，项目里的 AI 和电脑都带上了图标。",
      },
      {
        en: "New project asks for a name, what to work on and a folder (your last one is ticked), then opens the conversation with that sent. Click a project's name to open it; an empty one starts with the coordinator's welcome.",
        zh: "“新建项目”只要填名称和想做什么，文件夹默认勾上你最近用的，创建后直接打开对话，这句话已经发出。点项目名就能打开它；空项目会先显示 coordinator 的欢迎语，输入框一直都在。",
      },
      {
        en: "A project's Overview is one page: threads grouped by what needs you, is ready for review or is working, and beside them the pull requests and branches they made and scheduled tasks that message the coordinator at set times.",
        zh: "项目的概览在一页里显示全部内容：线程按“需要你 / 待审阅 / 工作中”分组，旁边是线程开的 PR 和分支，以及到点给 coordinator 发你写好的消息的定时任务。",
      },
      {
        en: "In Agent Orchestration, deleting a project or conversation, merging and the other steps that need your yes now ask in the Dashboard's own dialog, not a browser pop-up.",
        zh: "在 Agent 编排里，删除项目或对话、合并等需要你确认的操作，现在都在 Dashboard 自己的对话框里确认，不再弹出浏览器的提示框。",
      },
      {
        en: "The Agent Orchestration page, its upgrade page and the use cases page show project conversations, with new screenshots.",
        zh: "官网的 Agent 编排页面、升级页面和使用场景页面都换上了项目对话的介绍和新截图。",
      },
      {
        en: "Agents launched together send one Slack or webhook notice when the last of them finishes, with a line for each. An agent waiting for your approval still tells you at once.",
        zh: "一起启动的几个 Agent，会在最后一个结束时只发一条 Slack 或 webhook 通知，每个 Agent 各占一行。需要你批准的 Agent 仍然会马上通知你。",
      },
      {
        en: "Apps adds 20 services you connect with your own API key or access token, among them GitLab, Netlify, Figma, ClickUp, monday.com, Todoist, Calendly, Discord, Mailchimp, Stripe and Hugging Face. Keys are encrypted and deleted on disconnect.",
        zh: "Apps 新增 20 个用你自己的 API 密钥或访问令牌连接的服务，包括 GitLab、Netlify、Figma、ClickUp、monday.com、Todoist、Calendly、Discord、Mailchimp、Stripe 和 Hugging Face。密钥加密保存，断开连接即删除。",
      },
      {
        en: "When you pair a computer whose Agent is too old to choose a folder, the permissions step says to update the Agent before turning on file editing and terminal. Pairing the Chrome extension no longer keeps asking it for a home folder.",
        zh: "配对的电脑如果 Agent 版本太旧、无法选择目录，权限设置这一步会提示先更新 Agent，再开启文件编辑和终端。配对 Chrome 扩展时，页面也不会再反复向它询问主目录。",
      },
      {
        en: "The security policy, the architecture pages and the post on how RemoteArc works now explain in plain terms how your account, data and computers are protected.",
        zh: "安全策略、架构说明和“RemoteArc 是怎么工作的”这篇文章，现在用更直白的话说明你的账号、数据和电脑如何受到保护。",
      },
      {
        en: "Documentation pages leave room between the page title's divider and the first heading.",
        zh: "文档页标题下的分隔线和正文第一个标题之间留出了间距，不再挤在一起。",
      },
      {
        en: "On the Devices page, a Chrome extension's card says Chrome extension and, when offline, that it reconnects once Chrome is open, without the steps meant for computers.",
        zh: "设备页里，Chrome 扩展的卡片会写明“Chrome 扩展”；离线时说明打开 Chrome 后会自动重新连接，不再显示只适用于电脑的说明和按钮。",
      },
      {
        en: "The downloads page shows real screens of the iPhone app: approving a request, your computers at a glance and Arc at work.",
        zh: "下载页现在展示 iPhone 应用的真实截图：批准请求、一眼看清每台电脑，以及 Arc 替你干活的画面。",
      },
      {
        en: "The Dashboard's Security page opens with whether your AI has access and what waits for you. Always allowed shows each file or site and when you allowed it, and Recent access says plainly who did what: an AI app, Arc, a routine or you.",
        zh: "Dashboard 的安全页一打开就能看到 AI 现在能不能访问、有哪些事在等你处理。“始终允许”列出每个文件或网站以及允许的时间，“最近访问”用平实的话写明是谁做了什么：某个 AI 应用、Arc、例行任务或你自己。",
      },
      {
        en: "You can add up to 10 passkeys, one for each device or password manager, and sign in with any of them. If one is not added, the page says why, and removing one asks first in the Dashboard's own dialog.",
        zh: "最多可以添加 10 个 Passkey，每台设备或每个密码管理器一个，登录时用哪个都行。没添加成功时，页面会说明原因；移除 Passkey 前会先在 Dashboard 自己的对话框里确认。",
      },
      {
        en: "Recent access and the Overview's activity list what your AIs and you did. The Dashboard's own background checks on your browser tasks no longer fill them, and the checks listed before are hidden too.",
        zh: "安全页的“最近访问”和概览里的动态只列出你的 AI 和你自己做的事。Dashboard 在后台查看浏览器任务的记录不再刷满这两处，之前已经列出的也不再显示。",
      },
      {
        en: "When your AI asks for an API key or other secret, the request waits with your approvals on the Security page, in the phone app and in the desktop app, and your phone gets a notice. The link still works.",
        zh: "AI 向你要 API 密钥等机密时，请求会和其他审批一起出现在安全页、手机 App 和桌面 App 里，手机也会收到通知。原来的链接仍然可用。",
      },
      {
        en: "You can remember a secret on a computer. It is encrypted to that computer's own key, so RemoteArc cannot read it. Next time your AI asks for it there, one Allow is enough, with Face ID on the phone.",
        zh: "密钥可以记在某台电脑上：它用这台电脑自己的密钥加密，RemoteArc 读不到。AI 下次在这台电脑上再要时，点一下“允许”就行，手机上再验证一次 Face ID。",
      },
      {
        en: "Security lists the secrets remembered on your computers, and you can forget any of them. A secret request is shorter, with two buttons, and its page uses the Dashboard's neutral greys.",
        zh: "安全页列出各台电脑上记住的密钥，随时可以删除。密钥请求更简洁，只有两个按钮；AI 发来的填写页面也换成了和 Dashboard 一致的中性灰。",
      },
      {
        en: "Dashboard menu items show how many things wait for you there: approvals and secret requests on Security, and agents waiting for you on Agent Orchestration.",
        zh: "Dashboard 菜单会显示各处有几件事在等你：安全页的审批和密钥请求，以及 Agent 编排里等你决定的 Agent。",
      },
      {
        en: "A computer's list of browser tasks in the Dashboard now updates as soon as your AI starts or closes a task.",
        zh: "Dashboard 里电脑的浏览器任务列表，会在你的 AI 开始或关闭任务时立即更新。",
      },
      {
        en: "Your phone now tells you whenever something waits for you: a browser task step, a routine's decision, Arc's OK, a coding agent stopped on its computer, or a project's question. A routine waiting for you also shows in the Dashboard at once.",
        zh: "现在只要有事在等你，手机都会通知你：浏览器任务需要你操作、例程等你决定、Arc 等你确认、编程 Agent 需要你在电脑上处理，或项目在等你回答。等你决定的例程也会立刻出现在 Dashboard 里。",
      },
      { en: "Security improvements.", zh: "安全性改进。" },
    ],
  },
  {
    version: "2026.11.30",
    date: "2026-11-30",
    title: {
      en: "Live Desktop, the iPhone app on the App Store, and a new home page",
      zh: "实时桌面、iPhone 应用上架 App Store、全新首页",
    },
    changes: [
      {
        en: "Live Desktop, a remote desktop for your computers: on Pro and Max, watch a screen from the Dashboard or the phone app with Remote Arc's pointer and yours in their own colours, pause the AI, or use the mouse and keyboard yourself.",
        zh: "实时桌面，你电脑的远程桌面：在 Pro 和 Max 上，可以在 Dashboard 或手机 App 里查看电脑屏幕，Remote Arc 的指针和你的指针颜色不同；你可以暂停 AI，也可以亲自使用鼠标和键盘。",
      },
      {
        en: "Remote Arc for iPhone and iPad is on the App Store. It alerts you when an agent awaits approval, answers without Face ID, and adds Agent Orchestration and Devices settings. The new home page shows real app screens, five demos and each plan.",
        zh: "Remote Arc 的 iPhone 和 iPad 应用已在 App Store 上架，首页、下载页和产品页都用 App 的真实截图展示它。Agent 等你批准时，App 会发通知提醒你；在 App 里回答 Agent 也不再需要 Face ID。App 的设置里也新增了“Agent 编排”和“设备”。全新首页依次演示五个产品，并按产品列出每个套餐包含的内容。",
      },
      {
        en: "Share a computer with another account from its ⋮ menu on Devices: view only, edit files, or edit and run commands. Once they accept, their AI can use it, and its calls count toward both accounts' allowances.",
        zh: "在「设备」页电脑卡片的 ⋮ 菜单里，可以把电脑共享给另一个账户，并选择只读、读写文件或读写和终端。对方接受邀请后，对方的 AI 就能使用这台电脑，标明你是主人；这些调用同时计入双方的额度。",
      },
      {
        en: "Agent Orchestration: group messages wait for busy agents and fold to one line; groups go in projects; pin, archive or delete agents; Resume shows each session on a card; Settings sets defaults for new agents, drafts and merging.",
        zh: "Agent 编排：发给群组的消息会等还在工作的 Agent 做完这一步再送达，Agent 之间的消息折叠成一行；可以把群组放进项目，置顶、归档或删除会话；“继续会话”里每个会话单独一张卡片；设置里新增“Agent 编排”：新 Agent 的默认设置、以草稿创建 PR、合并方式等。",
      },
      {
        en: "Each AI connection shows a short code your AI repeats when asked which it is. Connect a new AI adds Antigravity. Devices lists computers and browsers apart; a computer's page shows its disks, battery and system, set in Settings > Devices.",
        zh: "每条 AI 连接都显示一个短识别码，问 AI「你是哪条连接」，它会回答同一个识别码，也不再把已关闭的设备显示为最近使用。设备页把电脑和浏览器分开列出；每台电脑的详情里能看到磁盘剩余空间、电池、系统和处理器，快满的磁盘会标出来，显示哪些可以在设置的“设备”里选。「连接新的 AI」新增 Antigravity，Dashboard 和手机 App 都已加入，一键复制 MCP 配置并打开说明。",
      },
      {
        en: "Your AI can move files of up to 50 GiB onto and between your computers. Agents take attachments up to 90 MB and Arc documents up to 20 MB. Free includes 1 GB of data transfer a month, and Arc credits are now called AI model credits.",
        zh: "AI 现在可以把最大 50 GiB 的文件传到你的电脑上，或在电脑之间传输；发给 Agent 的附件最大 90 MB，给 Arc 的文档最大 20 MB。Free 每月包含 1 GB 数据传输额度。Arc Credits 更名为 AI 模型 Credits。",
      },
      {
        en: "A rebuilt Overview, also the phone app's first tab, lists what needs you first, one button each; computers show their preset, AIs the computer they last used. A computer's settings each save; sign-in pages match the Dashboard.",
        zh: "Overview 全新改版，手机 App 首页同步改版：需要你处理的事排在最前，每项配一个按钮；三个数字直接打开对应页面；每台电脑显示当前生效的预设，每个 AI 显示它最近用过的电脑；最近动态用日常说法描述，重复的合并成一行；MCP 地址在「你的 AI」里一键复制。「开始使用」卡片直接展示完整的配对向导，Pro 试用横幅说明 Pro 能解锁什么。登录窗口与 Dashboard 保持一致。同一台电脑的多项设置各自独立保存，「权限与文件」里当前生效的预设会以动效高亮。",
      },
      {
        en: "In mainland China, pay for Pro or Max once with Alipay, for a month or a year. Switching plans replaces an unfinished checkout. Emails follow unfinished checkouts, low Free calls, ended trials and failed payments, and say what plans add.",
        zh: "在中国大陆，Pro 和 Max 可以用支付宝一次性购买 1 个月或 1 年，不自动续费。结账时改选其他套餐会直接替换未完成的结账。结账未完成、Free 调用快用完、试用结束或扣款被拒时，你都会收到邮件；欢迎邮件和付款确认邮件会说明套餐带来的能力。",
      },
    ],
  },
  {
    version: "2026.11.29",
    date: "2026-11-29",
    title: {
      en: "AI connections, Antigravity agents, agent groups and a softer dark mode",
      zh: "AI 连接、Antigravity Agent、Agent 分组和更柔和的深色模式",
    },
    changes: [
      {
        en: "Pro and Max can add computers beyond their plan, each billed monthly, from Devices or Settings → Plan & usage. Fewer computers take effect at the next renewal.",
        zh: "Pro 和 Max 可以在套餐之外加电脑，每台按月计费，在「设备」或「设置 → 套餐与用量」里添加。减少电脑数量从下次续费起生效。",
      },
      {
        en: "When an account's computers are full, pairing now offers the right next step: Pro for Free accounts, and more computers for Pro and Max.",
        zh: "电脑数量已满时，配对页会给出对应的下一步：免费账号升级 Pro，Pro 和 Max 直接加电脑。",
      },
      {
        en: "Invite friends from Settings: once a friend who signed up through your link connects a computer and their AI uses it, you both get 5,000 extra calls that month.",
        zh: "可以在「设置 → 邀请好友」里邀请好友：好友通过你的链接注册、连上电脑并让 AI 用过一次后，你们当月各多得 5,000 次调用。",
      },
      {
        en: "The pricing page and checkout lead Pro and Max with agent groups: several AI agents working on one project at once, each on its own part.",
        zh: "定价页和结账页把 Agent 群组放在 Pro 和 Max 的第一条：多个 AI Agent 同时做一个项目，各做其中一部分。",
      },
      {
        en: "AI connections: give each connected AI a name, choose which computers it may use, and see when and where it was last used.",
        zh: "AI 连接：给每个连接的 AI 起名字，选择它能用哪些电脑，并查看它最近一次在何时、哪台电脑上使用。",
      },
      {
        en: "When you connect an AI, the consent page shows which AI is asking and lets you choose its computers; connecting it again continues the same connection.",
        zh: "连接 AI 时，授权页会显示是哪个 AI 在请求，并可以选择它能用的电脑；再次连接会接着用原来的连接。",
      },
      {
        en: "Dark mode is softer, with four depths to choose from in Settings → Appearance.",
        zh: "深色模式更柔和，可以在「设置 → 外观」里从四种深度中选择。",
      },
      {
        en: "Each AI and each computer's system has its logo, and every switch looks the same.",
        zh: "每个 AI 和每台电脑的系统都有自己的图标，所有开关的样式也统一了。",
      },
      {
        en: "Agent Orchestration: start a new agent from one task box, with a checklist that shows whether the computer, the folder and the agent are ready.",
        zh: "Agent 编排：在一个任务框里启动新 Agent，启动前的清单会显示电脑、文件夹和 Agent 是否就绪。",
      },
      {
        en: "Agent Orchestration runs Antigravity beside Claude Code and Codex, on your own Google AI subscription.",
        zh: "Agent 编排新增 Antigravity，与 Claude Code、Codex 并列，使用你自己的 Google AI 订阅。",
      },
      {
        en: "Claude Code and Antigravity agents start in Auto: they carry on without asking at each step, and the agent's own safety checks hold back risky ones.",
        zh: "Claude Code 和 Antigravity Agent 默认使用 Auto 模式：不再每一步都询问，由 Agent 自己的安全检查拦下有风险的操作。",
      },
      {
        en: "Gemini CLI is not offered for new agents for now; earlier Gemini CLI sessions stay readable.",
        zh: "新 Agent 暂不提供 Gemini CLI；之前的 Gemini CLI 会话仍可查看。",
      },
      {
        en: "Agents started together, from the Dashboard or the phone, form a group: one message reaches all of them, and they can message each other.",
        zh: "从 Dashboard 或手机一起启动的 Agent 组成一组：一条消息发给组里所有 Agent，它们之间也能互相发消息。",
      },
      {
        en: "Max starts up to ten agents in one launch; Pro starts up to five.",
        zh: "Max 一次最多启动 10 个 Agent；Pro 最多 5 个。",
      },
      {
        en: "Sign in to more than one Claude Code or Codex account on a computer, and choose which one new agents use. Sign-ins stay on that computer.",
        zh: "一台电脑上可以登录多个 Claude Code 或 Codex 账号，并选择新 Agent 使用哪一个。登录信息只保存在那台电脑上。",
      },
      {
        en: "Send photos, files, Skills and other agents along with a message to an agent.",
        zh: "给 Agent 发消息时，可以附上照片、文件、Skill 和其他 Agent。",
      },
      {
        en: "Each computer shows its own Claude Code and Codex usage, and how recent that reading is.",
        zh: "每台电脑显示自己的 Claude Code 和 Codex 用量，并标明这份数据是多久之前的。",
      },
      {
        en: "Before an agent starts, the checklist shows whether Codex is signed in on that computer, and a Codex agent's later replies count only their own tokens.",
        zh: "启动 Agent 前，清单会显示那台电脑上的 Codex 是否已登录；Codex Agent 后续回复的用量只计算它自己用掉的 token。",
      },
      {
        en: "On Windows, Codex agents also run with the Codex desktop app's own Codex, and the conversation says what to change when Windows keeps Codex's sandbox from running commands.",
        zh: "在 Windows 上，Codex Agent 也可以直接使用 Codex 桌面应用自带的 Codex；当 Windows 阻止 Codex 的沙盒运行命令时，对话里会说明需要改什么。",
      },
      {
        en: "Each agent's message box shows its usage as a ring; hover over it, or tap it on the phone, for the details.",
        zh: "每个 Agent 的输入框用圆环显示用量；鼠标悬停（手机上轻点）即可查看详情。",
      },
      {
        en: "A message to a whole group of agents opens from a button, and groups carry a Group badge in the agent list.",
        zh: "给整组 Agent 发消息改为点按钮展开，Agent 列表里的分组带有「群组」标记。",
      },
      {
        en: "Agent conversations read like a chat: your messages on the right, the agent's answers as formatted text.",
        zh: "Agent 对话按聊天的方式排版：你的消息在右侧，Agent 的回答以排好版的文字显示。",
      },
      {
        en: "Name a group of agents, for example after its project, add a new agent to it, take one out, and rename any agent.",
        zh: "可以给 Agent 群组起名字（例如用项目名），往群组里添加新的 Agent、把某个 Agent 移出群组，也可以给任何 Agent 重命名。",
      },
      {
        en: "Type to an agent while it works: the message waits and goes out when the agent finishes its step, or stops it and goes out at once.",
        zh: "Agent 工作时也可以输入：消息会排队，等 Agent 这一步结束后自动发出，也可以停下它立即发出。",
      },
      {
        en: "What an agent's commands print is folded under each command until you open it.",
        zh: "Agent 运行命令的输出默认收起在每条命令下面，点开才显示。",
      },
      {
        en: "AI connections that have not been used for 30 days fold away, and can be disconnected together; each connection shows where and with what it was last used, and a computer's AI connections have their own tab.",
        zh: "30 天没用过的 AI 连接会收起，可以一起断开；每条连接会显示它最近在哪台电脑、用什么客户端使用；每台电脑的 AI 连接有了单独的标签页。",
      },
      {
        en: "Claude connections that were first seen when used now show Claude's logo, and the model menu no longer overlaps its entries.",
        zh: "首次使用时才记录的 Claude 连接现在会显示 Claude 图标；模型菜单里的选项也不再重叠。",
      },
      {
        en: "Continue a Claude Code or Codex session that was started on a computer, from the Dashboard or the phone.",
        zh: "在电脑上开始的 Claude Code 或 Codex 会话，可以在 Dashboard 或手机上接着继续。",
      },
      {
        en: "Codex agents also work in a folder that is not a Git repository, so a continued Codex session answers your next message instead of failing.",
        zh: "Codex Agent 也能在不是 Git 仓库的文件夹里工作，接着继续的 Codex 会话会回复你的下一条消息，不再直接失败。",
      },
      {
        en: "Hand a session from a computer to another agent: choose Claude Code, Codex or Antigravity beside it, and that agent reads the earlier conversation before it answers your next message.",
        zh: "电脑上的会话可以交给另一个 Agent 接手：在会话旁选择 Claude Code、Codex 或 Antigravity，它会先读之前的对话，再回复你的下一条消息。",
      },
      {
        en: "The list of sessions on a computer leaves out the ones Codex starts for itself, such as reviewing its own approval requests.",
        zh: "电脑上的会话列表不再显示 Codex 自己启动的会话，比如它审查自身审批请求时开的会话。",
      },
      {
        en: "When an agent cannot start or a request fails, the Dashboard says why in plain words.",
        zh: "Agent 无法启动或请求失败时，Dashboard 会直接说明原因。",
      },
      {
        en: "Codex installs from the Dashboard on a computer without Node.js, which is installed with it.",
        zh: "在没有 Node.js 的电脑上，也能从 Dashboard 安装 Codex，Node.js 会一起装好。",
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
        en: "When you pair a computer, each permission has its own switch, all on to start. Reading files and the background connection stay on; file editing and the terminal can be turned off.",
        zh: "配对电脑时，每项权限都有自己的开关，默认全部开启。读取文件和后台连接始终开启；编辑文件和终端可以关闭。",
      },
      {
        en: "Sign in with Apple, beside Google and email.",
        zh: "新增通过 Apple 登录，与 Google 和邮箱登录并列。",
      },
      {
        en: "Arc keeps working for anyone who has Credits left.",
        zh: "只要还有 Credits，Arc 就能继续工作。",
      },
      {
        en: "A question mark on Devices explains how access works.",
        zh: "设备页上的问号会说明访问权限是怎么运作的。",
      },
      {
        en: "Website: the computer use, Agent Orchestration and browser extension pages open with a short header and say plainly what each one does.",
        zh: "官网：Computer Use、Agent 编排和浏览器扩展的产品页改用简洁的页头，直接说明各自能做什么。",
      },
      {
        en: "Website: a trust center, a guide to connecting Antigravity, and Free is 10,000 calls a month with no separate limit on writes.",
        zh: "官网：新增信任中心和 Antigravity 连接指南；免费版每月 10,000 次调用，不再单独限制写入次数。",
      },
      {
        en: "From December 1, once Free's monthly calls are used up, your AI's calls pause until the monthly reset instead of slowing down; start the Pro trial or upgrade to keep going.",
        zh: "从 12 月 1 日起，免费版当月调用用完后，AI 的调用会暂停到月度重置，不再降速继续；想继续使用，可以开始 Pro 试用或升级。",
      },
      {
        en: "Website: the use cases page shows real screenshots of Arc, Connect, the browser extension, computer use and Agent Orchestration, and which plan suits each role.",
        zh: "官网：使用场景页换成 Arc、Connect、浏览器扩展、Computer Use 和 Agent 编排的真实截图，并说明每种角色适合哪个套餐。",
      },
      {
        en: "Easier to read: secondary text meets 4.5:1 contrast, and focus rings show only when you use the keyboard.",
        zh: "更易读：次要文字的对比度达到 4.5:1，焦点框只在使用键盘时出现。",
      },
      {
        en: "The sidebar is a little wider, so Agent Orchestration and its Beta label stay on one line.",
        zh: "侧边栏略微加宽，「Agent 编排」和它的 Beta 标记不再折行。",
      },
      { en: "Security and reliability improvements.", zh: "安全性和稳定性改进。" },
    ],
  },
];

/** Where a release is on the website's /releases page. */
export const cloudReleaseAnchor = (version: string) => "cloud-" + version.replaceAll(".", "-");
