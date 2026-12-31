import type { DocSection } from "../catalog.js";

export const computerUseSections: DocSection[] = [
  {
    heading: { en: "What computer use does", zh: "Computer Use 能做什么" },
    text: {
      en: "Computer use lets your AI see the screen of a paired computer and use its mouse and keyboard, the way a person would. It finishes the steps that live in a desktop app with no API, command line or file to work through, and it does what you ask in any app you name.",
      zh: "Computer Use（桌面控制）让你的 AI 看到已配对电脑的屏幕，并像人一样使用鼠标和键盘。它负责那些只能在桌面应用里完成、没有 API、命令行或文件可用的步骤，也可以按你的要求操作你指定的任何应用。",
    },
    list: {
      items: [
        {
          en: "desktop_snapshot returns a screenshot of one display, the visible windows and, on Windows, the controls of the window in front, each with a reference the AI can click.",
          zh: "desktop_snapshot 返回一个显示器的截图和可见窗口列表；在 Windows 上还会返回前台窗口的控件，每个控件都有 AI 可以直接点击的引用。",
        },
        {
          en: "desktop_act clicks, double-clicks, scrolls, drags, types text, presses key combinations such as Ctrl+S, or brings a window to the front, on the screen the AI last looked at.",
          zh: "desktop_act 在 AI 最近一次看到的屏幕上点击、双击、滚动、拖动、输入文字、按组合键（如 Ctrl+S），或把某个窗口切到前台。",
        },
        {
          en: "It works with ChatGPT, Claude, Gemini, Grok Build and any MCP client that shows images, on the computers you pair, wherever you are.",
          zh: "它适用于 ChatGPT、Claude、Gemini、Grok Build 以及任何能显示图片的 MCP 客户端，可以操作你配对的任意一台电脑，不论你人在哪里。",
        },
        {
          en: "Arc, routines and Agent Orchestration can use it too. They ask you on your phone and in the Dashboard first, and you allow them for an hour, unless you set AI to Always for that computer.",
          zh: "Arc、例程和 Agent 编排也能使用。它们会先在手机和 Dashboard 上问你，你允许后可以用一小时；除非你在那台电脑上把 AI 设为“不用问”。",
        },
      ],
    },
    paragraphs: [
      {
        en: "Files, commands, Apps and Browser Runner are faster and easier to verify, so your AI uses them first and keeps computer use for the steps nothing else can reach.",
        zh: "文件、命令、Apps 和 Browser Runner 更快，也更容易核对结果，所以 AI 会优先使用它们，只有其他工具做不到的步骤才用 Computer Use。",
      },
    ],
  },
  {
    heading: { en: "Turn it on for a computer", zh: "为一台电脑开启" },
    text: {
      en: "Computer use is included with Pro and Max, and the Pro trial. It is a separate permission for each computer, and it is off until you turn it on.",
      zh: "Computer Use 包含在 Pro 和 Max 套餐（以及 Pro 试用）中。它是每台电脑单独的权限，在你开启之前一直是关闭的。",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "Update the RemoteArc Agent on a Windows 10 (version 1607 or later) or Windows 11 computer, on a Mac, or on Linux signed in to an X11 (Xorg) session. Wayland sessions are not supported yet.",
          zh: "在 Windows 10（1607 或更高版本）、Windows 11、Mac，或登录在 X11（Xorg）会话下的 Linux 电脑上，把 RemoteArc Agent 更新到最新版本。暂不支持 Wayland 会话。",
        },
        {
          en: "On a Mac, the first time the AI looks at the screen macOS asks to allow the Agent. In System Settings, Privacy & Security, turn on RemoteArc under Screen & System Audio Recording and under Accessibility; an older Agent appears there as Remote Arc or remotelink. If RemoteArc is listed twice, turn on both. Until the two permissions are on, the AI is told which one is missing.",
          zh: "在 Mac 上，AI 第一次查看屏幕时，macOS 会请求允许 Agent。在“系统设置”>“隐私与安全性”中，在“屏幕与系统录音”和“辅助功能”下打开 RemoteArc（旧版 Agent 显示为 Remote Arc 或 remotelink）。如果列表里有两个 RemoteArc，两个都打开。两项权限都打开之前，AI 会收到缺少哪一项的提示。",
        },
        {
          en: "In the Dashboard, open Devices, choose the computer and turn on Desktop control. The Edit files and Full access presets also turn it on, and Read only turns it off, until you have set it yourself. After that, a preset leaves it as you set it.",
          zh: "在 Dashboard 中打开“设备”，选择这台电脑并开启“桌面控制”。在你自己设置过它之前，“可改文件”和“完全访问”预设也会开启它，“只读”预设会关闭它；设置过以后，预设不再改动它。",
        },
        {
          en: "Ask your AI to look at that computer's screen, for example: “Take a screenshot of my office PC and tell me which apps are open.”",
          zh: "让 AI 查看那台电脑的屏幕，例如：“截一张我办公室电脑的屏幕，告诉我开着哪些应用。”",
        },
      ],
    },
    note: {
      en: "Computer use can do what a person at the keyboard can do in an unlocked session, apart from the blocked windows below: it can open any app, including a terminal, and act in apps you are signed in to. Turn it on only for computers where you would allow that.",
      zh: "Computer Use 能做坐在键盘前的人在未锁定会话中能做的事（下文列出的受保护窗口除外）：它可以打开任何应用，包括终端，并在你已登录的应用里操作。只在你允许这样做的电脑上开启。",
    },
  },
  {
    heading: { en: "You stay in control", zh: "控制权始终在你" },
    text: {
      en: "You and the AI can use the computer at the same time, and you can stop it whenever you like. RemoteArc enforces these rules on the computer itself, whatever the AI asks for.",
      zh: "你和 AI 可以同时使用这台电脑，你也可以随时让它停下。这些规则由电脑上的 Agent 强制执行，不管 AI 请求什么。",
    },
    list: {
      items: [
        {
          en: "Open Live Desktop from the small screen icon on the computer's card, in the Dashboard or the phone app, to watch it live: RemoteArc's pointer is orange and yours is blue. On the Dashboard, Settings > Desktop control has every computer's switch and choices in one place, with Live Desktop's picture quality and first screen; the phone's Settings has those two as well.",
          zh: "在 Dashboard 或手机 App 的电脑卡片上点小屏幕图标打开实时桌面，就能实时看到这台电脑：RemoteArc 的光标是橙色，你的是蓝色。在 Dashboard 的“设置”>“桌面控制”中可以集中管理每台电脑的开关和选项，并设置实时桌面的画质和打开时显示的屏幕；手机 App 的“设置”里也有这两项。",
        },
        {
          en: "Choose the picture under Quality in Live Desktop: Automatic, the best your plan has, or 720p, which uses the least data. Automatic gets lighter when the connection is slow. How sharp it can be depends on your plan, the computer's screen and the connection, up to 2K (2560 pixels wide) at 60 frames a second; more than 720p needs Agent 0.9.2 or later.",
          zh: "在实时桌面的“画质”里选择：自动、套餐里最好的，或最省流量的 720p。选“自动”时，网络慢画面会变轻。画面能有多清晰取决于套餐、电脑的屏幕和网络，最高为 2K（2560 像素宽）、每秒 60 帧；超过 720p 需要 0.9.2 或更高版本的 Agent。",
        },
        {
          en: "While nobody uses Live Desktop, its picture drops to 720p after 5 minutes, whichever quality you chose, and comes back as soon as you move the mouse or tap. You can make that 15 minutes for your account in Settings. A view nobody uses for 30 minutes closes, and Keep watching opens it again.",
          zh: "实时桌面没人操作时，不管选了哪种画质，5 分钟后都会降到 720p；动一下鼠标或点一下画面就恢复。可以在“设置”里为你的账号改成 15 分钟。30 分钟没人操作，画面会关闭；点“继续观看”就能重新打开。",
        },
        {
          en: "Keep working while the AI works. When it clicks, it borrows the pointer for a moment and puts it back where you left it. If a different window is now where it meant to click, the click is refused and it looks again.",
          zh: "AI 工作时你可以继续用电脑。它点击时会短暂借用鼠标，点完放回你原来的位置；如果它要点的地方已经换成了别的窗口，这次点击会被拒绝，它会重新截图。",
        },
        {
          en: "Open Desktop control in a computer's settings to set the two apart. AI: Off, Ask first or Always. You, in Live Desktop: Watch or Control, which lets you click and type wherever you are. With AI off you can still watch and control, and your AI sees nothing of the screen. The first time you turn it on, it starts with Ask first and Watch.",
          zh: "在这台电脑的设置里点开“桌面控制”，可以分开设置。AI：关、先问我或不用问。你自己，在 Live Desktop 里：只看，或看和操作，选后者在哪里都能直接点击和输入。AI 关掉以后，你照样能看和操作，AI 看不到屏幕。第一次打开时，是“先问我”和“只看”。",
        },
        {
          en: "Pause AI in Live Desktop stops it at its next step. It stays paused until you resume it, and then it takes a new screenshot before it continues. Commands and file work go on; to stop those too, pause the computer on the Devices page. With Agent 2.0 or later you can still watch and use a paused computer in Live Desktop yourself.",
          zh: "在实时桌面里点「暂停 AI」，它会在下一步之前停下，一直暂停到你恢复为止；恢复后它会先重新截图再继续。命令和文件操作不受影响；要连这些一起停，请在设备页面暂停这台电脑。Agent 2.0 或更高版本上，电脑暂停以后，你自己仍然可以在实时桌面里看和操作。",
        },
        {
          en: "Typing is refused when a different window came to the front since the screenshot, so keys never land in a window the AI has not seen.",
          zh: "如果截图后前台换成了别的窗口，输入会被拒绝，按键永远不会落到 AI 没看到的窗口里。",
        },
        {
          en: "Password managers, keyring and polkit prompts, screen lockers and Windows security and sign-in windows are painted over in screenshots, their titles and controls are never read, and they never receive input. Password fields never report their value.",
          zh: "密码管理器、密钥环和 polkit 授权提示、锁屏程序，以及 Windows 安全和登录窗口在截图中会被遮住，不会读取它们的标题和控件，也不会向它们发送任何输入。密码框永远不会返回内容。",
        },
        {
          en: "A locked computer, the lock screen and UAC prompts are refused. Each screenshot can be acted on for two minutes.",
          zh: "电脑锁定、显示锁屏或 UAC 提示时会拒绝操作。每张截图的有效期是两分钟。",
        },
        {
          en: "When a step needs a person, such as signing in or entering a code, the AI can ask you: your phone and the Dashboard get a notification that opens Live Desktop, and it carries on once you say it is done.",
          zh: "遇到需要人来做的步骤（比如登录或输入验证码），AI 可以请你帮忙：手机和 Dashboard 会收到通知，点开就是实时桌面；你说做完了，它就接着做。",
        },
        {
          en: "One AI uses a computer's desktop at a time, until it has been idle for a minute. You are not counted: you can always use the computer alongside it.",
          zh: "同一时间只有一个 AI 使用一台电脑的桌面，直到它空闲一分钟。你不算在内：你随时都可以和它一起用这台电脑。",
        },
      ],
    },
  },
  {
    heading: { en: "What is sent and stored", zh: "发送和保存的内容" },
    text: {
      en: "Screenshots and the text of controls pass through RemoteArc to the AI provider you chose, like the output of any other tool. RemoteArc does not store screenshots.",
      zh: "截图和控件文字会像其他工具的结果一样，经过 RemoteArc 发送给你选择的 AI 服务商。RemoteArc 不保存截图。",
    },
    list: {
      items: [
        {
          en: "Audit records name the tool, the computer, the time and the outcome, never the screenshot or the text typed.",
          zh: "审计记录只包含工具名、电脑、时间和结果，不包含截图或输入的文字。",
        },
        {
          en: "A screenshot is a JPEG of up to 1,920 pixels wide and 1.5 MB, so it costs your AI client context like any image.",
          zh: "截图是最宽 1920 像素、最大 1.5 MB 的 JPEG，会像其他图片一样占用 AI 客户端的上下文。",
        },
      ],
    },
  },
  {
    heading: { en: "Limits", zh: "限制" },
    text: {
      en: "Each step is a screenshot, a decision by the model and an action, which takes a few seconds. That suits forms, settings and office apps, not anything that needs fast reactions.",
      zh: "每一步都是“截图、模型判断、执行操作”，需要几秒钟。适合表单、设置和办公软件，不适合需要快速反应的事情。",
    },
    list: {
      items: [
        {
          en: "Windows does not let a normal program send input to an app running as administrator. Ask the user to do that step, or run the app normally.",
          zh: "Windows 不允许普通程序向以管理员身份运行的应用发送输入。这一步请用户自己完成，或以普通权限运行该应用。",
        },
        {
          en: "Games with anti-cheat software block simulated input, and automating them can break their terms and get an account banned. Do not use computer use for them.",
          zh: "带反作弊的游戏会拦截模拟输入，自动化操作还可能违反游戏条款、导致封号。不要用 Computer Use 玩这类游戏。",
        },
        {
          en: "Web pages are better handled by Browser Runner, which reads the page itself and never sends a form twice.",
          zh: "网页更适合交给 Browser Runner，它直接读取网页内容，并且不会重复提交表单。",
        },
        {
          en: "A screenshot shows one display; the AI can ask for another. On macOS and Linux the AI works from the screenshot and the window list, without the controls of the window in front. On a Mac, key combinations use Command: the AI presses cmd+s to save.",
          zh: "一张截图只包含一个显示器，AI 可以指定其他显示器。在 macOS 和 Linux 上，AI 依靠截图和窗口列表操作，不读取前台窗口的控件。在 Mac 上，快捷键使用 Command：保存是 cmd+s。",
        },
      ],
    },
  },
  {
    heading: { en: "When the AI is refused", zh: "AI 被拒绝时" },
    text: {
      en: "Every refusal starts with a code the AI can act on.",
      zh: "每次拒绝都以一个错误码开头，AI 可以据此处理。",
    },
    list: {
      items: [
        {
          en: "TOOL_DISABLED: computer use is off for that computer. Turn it on in the Dashboard.",
          zh: "TOOL_DISABLED：这台电脑没有开启 Computer Use，请在 Dashboard 中开启。",
        },
        {
          en: "PLAN_UPGRADE_REQUIRED: the account's plan does not include computer use. It is part of Pro and Max; the refusal carries an upgrade link.",
          zh: "PLAN_UPGRADE_REQUIRED：账号当前套餐不包含 Computer Use。它属于 Pro 和 Max 套餐，拒绝信息中附有升级链接。",
        },
        {
          en: "DESKTOP_AI_PAUSED: you paused the AI in Live Desktop. It waits until you resume it.",
          zh: "DESKTOP_AI_PAUSED：你在实时桌面里暂停了 AI，它会一直等到你恢复。",
        },
        {
          en: "DESKTOP_SCREEN_CHANGED: a different window is now where the AI meant to click. It takes a new screenshot.",
          zh: "DESKTOP_SCREEN_CHANGED：AI 要点击的位置已经换成了别的窗口，它会重新截图。",
        },
        {
          en: "DESKTOP_BUSY: another AI is using this computer's desktop. The AI waits a minute, then takes a new screenshot.",
          zh: "DESKTOP_BUSY：另一个 AI 正在使用这台电脑的桌面，AI 会等一分钟再重新截图。",
        },
        {
          en: "DESKTOP_APPROVAL_REQUIRED: Arc, a routine or an agent is waiting for you to allow it, on your phone or in the Dashboard.",
          zh: "DESKTOP_APPROVAL_REQUIRED：Arc、例程或 Agent 正在等你在手机或 Dashboard 上允许。",
        },
        {
          en: "DESKTOP_FOCUS_CHANGED and DESKTOP_STALE_SNAPSHOT: the screen changed. The AI takes a new screenshot.",
          zh: "DESKTOP_FOCUS_CHANGED 和 DESKTOP_STALE_SNAPSHOT：屏幕已经变化，AI 会重新截图。",
        },
        {
          en: "DESKTOP_APP_BLOCKED: the step is in a password manager or a security prompt. The person does it. A system password prompt (for example from an install) also notifies you on your phone: answer or cancel it at the computer or in Live Desktop, which shows you your whole screen.",
          zh: "DESKTOP_APP_BLOCKED：这一步在密码管理器或安全提示里，需要人来完成。系统密码框（比如安装软件时弹出）还会通知你的手机：在电脑前或实时桌面里输入或取消，实时桌面会显示完整的屏幕。",
        },
        {
          en: "DESKTOP_LOCKED, DESKTOP_UNSUPPORTED and DESKTOP_UNATTENDED_UNSUPPORTED: the computer is locked, cannot offer computer use, or nobody is in the conversation.",
          zh: "DESKTOP_LOCKED、DESKTOP_UNSUPPORTED 和 DESKTOP_UNATTENDED_UNSUPPORTED：电脑已锁定、不支持 Computer Use，或当前不是用户本人的对话。",
        },
      ],
    },
  },
];
