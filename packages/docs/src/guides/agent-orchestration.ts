import type { DocSection } from "../catalog.js";

export const agentOrchestrationSections: DocSection[] = [
  {
    heading: { en: "What Agent Orchestration does", zh: "Agent 编排能做什么" },
    text: {
      en: "Agent Orchestration runs the coding agents you already use, Claude Code, Codex and Antigravity, on any of your paired computers, from the Dashboard. Each agent works in its own Git worktree and branch, so several can work on the same repository at once without touching your checkout or each other. Agent Orchestration is in beta.",
      zh: "Agent 编排在 Dashboard 里，把你已经在用的编程 Agent（Claude Code、Codex 和 Antigravity）运行在任意一台已配对的电脑上。每个 Agent 都在独立的 Git worktree 和分支中工作，所以多个 Agent 可以同时处理同一个仓库，既不影响你的工作目录，也不会互相干扰。Agent 编排目前处于 Beta 阶段。",
    },
    list: {
      items: [
        {
          en: "Every agent you open is a tab, marked with its agent. Choose a layout: Single, Split (two side by side, with a divider you can drag), Focus (one large, two beside it) or Grid (up to four). Choosing a tab puts that agent first in view, and any pane can be maximised. The list on the left groups your agents by computer and repository, and can be collapsed or resized; Expand workspace turns the Dashboard menu into icons so the agents fill the screen.",
          zh: "每个打开的 Agent 都是一个标签页，并标着是哪个 Agent。可以选择布局：单个、左右（两个并排，中间的分隔线可以拖动）、主次（一个大的，旁边两个）或四宫格（最多四个）。点击标签页会把那个 Agent 放到视图的第一位，任何一个窗格都可以最大化。左侧列表按电脑和仓库分组列出所有 Agent，可以收起或调整宽度；“展开工作区”会把 Dashboard 菜单收成图标，让 Agent 铺满屏幕。",
        },
        {
          en: "Each conversation reads like Claude Code: the agent's replies, each tool it used with what it returned, and its to-do list, as it works.",
          zh: "每段对话的样子和 Claude Code 一样：Agent 的回复、用过的每个工具及其返回结果、它的待办清单，都会在工作时实时显示。",
        },
        {
          en: "Send a follow-up when an agent replies. It continues the same session in the same worktree, as if you typed it in its terminal.",
          zh: "Agent 回复后可以继续发消息，它会在同一个 worktree 里接着原来的会话工作，就像你在它的终端里输入一样。",
        },
        {
          en: "On a computer with an up-to-date RemoteArc Agent, Claude Code keeps running between your messages: what it prints shows up in the Dashboard as it works, and your answers reach it at once.",
          zh: "在 RemoteArc Agent 为最新版本的电脑上，Claude Code 会在两条消息之间保持运行：它输出的内容会在工作时实时显示在 Dashboard 中，你的回答也会立即送达。",
        },
        {
          en: "Review every change against the commit the agent started from, then create a pull request or merge the branch into the one you were on.",
          zh: "对照 Agent 起始提交查看每一处改动，然后创建 Pull Request，或把分支合并回你原来所在的分支。",
        },
        {
          en: "See your Claude Code and Codex 5-hour and 7-day usage as they report it, and tokens and cost for every reply.",
          zh: "查看 Claude Code 和 Codex 报告的 5 小时和 7 天用量，以及每次回复的 token 和费用。",
        },
        {
          en: "Get a notification on Slack or a webhook when an agent replies, fails, or waits for your approval. Coding agents have their own switch in Settings, Notifications, apart from routine notices.",
          zh: "Agent 回复、失败或等待你批准时，通过 Slack 或 Webhook 收到通知。编程 Agent 在设置的通知里有单独的开关，和例程通知分开。",
        },
      ],
    },
  },
  {
    heading: { en: "Start an agent", zh: "启动一个 Agent" },
    text: {
      en: "An agent needs the agent installed and signed in on the computer, Full access for that computer in Devices, and a repository the computer lets RemoteArc write to.",
      zh: "启动 Agent 需要电脑上已安装并登录该 Agent、在“设备”中为这台电脑选择“完全访问”预设，并且仓库位于电脑允许 RemoteArc 写入的位置。",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "Install Claude Code, Codex or Antigravity on the computer and sign in once there, with your own subscription or API key. RemoteArc never sees your agent login.",
          zh: "在那台电脑上安装 Claude Code、Codex 或 Antigravity，并用你自己的订阅或 API Key 登录一次。RemoteArc 不会接触你的 Agent 登录信息。",
        },
        {
          en: "Make sure the repository is inside one of the computer's trusted write locations (Dashboard, Devices).",
          zh: "确认仓库位于这台电脑的可信写入位置之内（Dashboard >“设备”）。",
        },
        {
          en: "Let AI run commands on that computer. Every agent runs with terminal commands, which the Read only and Edit files presets in Devices leave off. With either of them, the workspace preflight says so before you start, and Allow commands turns them on there. The other AIs you have connected can then run commands on that computer too; turn Terminal off again in Devices whenever you like.",
          zh: "允许 AI 在这台电脑上运行命令。每个 Agent 都要用到终端命令，而“设备”里的“只读”和“可改文件”预设都没有开启终端；选了其中任何一个，工作区预检会在启动前告诉你，点“允许运行命令”就能在那里打开。打开后，你连上的其他 AI 也能在这台电脑上运行命令；随时可以在“设备”里重新关掉终端。",
        },
        {
          en: "In the Dashboard, open Agent Orchestration and choose + (New agent) to open the Launchpad. Under New agent, pick the agent and its mode, write what it should do, and choose the computer and repository. Under Parallel, give several agents a shared objective and each its own task, computer and model; they start together, each in its own worktree. Agents started together form a group: the list on the left shows them under one heading, with Open all to show them side by side, and while two or more of them are in view, Message all opens one message that reaches every agent of the group.",
          zh: "在 Dashboard 中打开“Agent 编排”，点击 +（新建 Agent）打开启动台。在“新建 Agent”中选择 Agent 和模式，写下要做的事，再选择电脑和仓库。在“并行”中给多个 Agent 一个共同目标，并为每个 Agent 设置各自的任务、电脑和模型；它们会一起启动，各自在独立的 worktree 中工作。一起启动的 Agent 组成一组：左侧列表把它们放在同一个标题下，点“全部打开”即可并排显示；当这组有两个或以上的 Agent 在视图中时，点“广播给这组”就能写一条消息，发给组里的每个 Agent。",
        },
        {
          en: "Before you start, the workspace preflight checks each computer: that the folder is a Git repository with a commit (or that the agent may work in the folder itself), and that the agent is installed and signed in there. The folder field suggests the repositories inside the computer's trusted folders. An agent that is missing can be installed from the form (Codex needs Node.js 18 or later), and Claude Code can be signed in from it: open its sign-in page in any browser, even on your phone, and paste the code back. Codex and Antigravity are signed in on the computer itself.",
          zh: "启动前，工作区预检会检查每台电脑：文件夹是否为有提交的 Git 仓库（或允许 Agent 直接在文件夹中工作），以及 Agent 是否已在那台电脑上安装并登录。文件夹一栏会列出这台电脑可信文件夹中的仓库。缺少的 Agent 可以直接在表单里安装（Codex 需要 Node.js 18 或更高版本）；Claude Code 也可以在表单里登录：在任意浏览器（手机也可以）打开它的登录页，再把代码粘贴回来。Codex 和 Antigravity 需要在那台电脑上登录。",
        },
      ],
    },
  },
  {
    heading: { en: "Continue a session from the computer", zh: "继续电脑上的会话" },
    text: {
      en: "The Launchpad's Resume entry lists the Claude Code and Codex sessions you started on a computer yourself, newest first. Continue one and it opens in its own folder with its earlier conversation; your next message resumes that same session. Its folder must be one of the computer's trusted folders.",
      zh: "启动台的“继续会话”会列出你自己在电脑上开始的 Claude Code 和 Codex 会话，最新的在前。继续某个会话后，它会在原来的文件夹里打开并显示之前的对话；你的下一条消息会接着这个会话。它所在的文件夹必须是这台电脑的可信文件夹。",
    },
  },
  {
    heading: {
      en: "Its own worktree, or the folder itself",
      zh: "独立 worktree，或直接在文件夹中",
    },
    text: {
      en: "By default each agent gets its own worktree and branch. To let it work in the folder itself, choose In the folder itself in the work mode menu beside the computer and folder. It then edits your checkout directly: one agent per folder, and with no branch of its own there is nothing to merge or turn into a pull request. A folder that cannot give a worktree has the agent work in the folder itself: one that is not a Git repository, has no commit yet, or that its repository does not keep (an ignored folder, say). If Git cannot make a worktree in a repository, the agent asks before it works in the folder itself. In a project whose folder holds other repositories, the coordinator starts each thread in the repository its work is in, with its own worktree there.",
      zh: "默认情况下每个 Agent 都有自己的 worktree 和分支。要让它直接在文件夹里工作，在电脑和文件夹旁边的工作方式菜单里选择“直接在文件夹中”。这样它会直接修改你的工作目录：每个文件夹只能有一个 Agent；因为没有自己的分支，所以也没有需要合并或创建 Pull Request 的内容。文件夹给不了 worktree 时，Agent 会直接在文件夹里工作：它不是 Git 仓库、还没有提交，或所属仓库没有收录它（比如被忽略的文件夹）。如果 Git 没能在仓库里建出 worktree，Agent 会先问你，再直接在文件夹里工作。如果项目的文件夹里有其他仓库，coordinator 会让每个线程在对应的仓库里工作，并在那里使用自己的 worktree。",
    },
  },
  {
    heading: { en: "Model and reasoning effort", zh: "模型与推理程度" },
    text: {
      en: "Beside the mode, choose the model and the reasoning effort, when you start an agent or for any message. Claude Code lists its aliases (fable, opus, sonnet, haiku), each named for its newest model. Codex lists the models its account offers, read from the Codex on that computer once it has run there, each with the effort levels it takes. Antigravity lists the models that Antigravity on that computer offers, with the effort in each name. You can also type any model name the agent knows. Claude Code takes low, medium, high, extra high or max effort, and Codex low to ultra as its model allows; Antigravity has no separate effort setting. Leave them empty to use the agent's own default. If the agent's account cannot use the model you chose, the agent works with its account's default model instead, and the conversation says so.",
      zh: "在模式旁边可以选择模型和推理程度，启动 Agent 时或每条消息都可以设置。Claude Code 列出它的别名（fable、opus、sonnet、haiku），每个都以其最新模型命名。Codex 列出它的账号可用的模型，从那台电脑上的 Codex 读取（需在那里运行过一次），并带有每个模型支持的推理程度。Antigravity 列出那台电脑上的 Antigravity 提供的模型，推理程度写在模型名里。也可以输入该 Agent 支持的任意模型名。Claude Code 支持低、中、高、超高和最大推理，Codex 支持低到极致（取决于模型）；Antigravity 没有单独的推理程度设置。留空则使用 Agent 自己的默认值。如果 Agent 登录的账号用不了你选的模型，它会改用这个账号的默认模型，并在对话里说明。",
    },
  },
  {
    heading: { en: "Modes and approvals", zh: "模式与批准" },
    text: {
      en: "A mode decides how much an agent may do without asking, and each agent's modes are its own. Claude Code and Antigravity start in Auto: the agent goes ahead and stops only for what its own checks find risky. Choose another when you start the agent, or under the message box for each message; Shift+Tab moves to the next mode.",
      zh: "模式决定 Agent 不经询问能做多少事，每个 Agent 的模式都是它自己的。Claude Code 和 Antigravity 默认是自动：Agent 直接去做，只在它自己的检查认为有风险时才停下。启动时可以换成别的模式，或在每条消息的输入框下方选择；按 Shift+Tab 切换到下一个模式。",
    },
    list: {
      items: [
        {
          en: "Claude Code: Auto (Claude Code's own safety checks decide; where Claude Code does not offer Auto, it starts in Ask before acting), Accept edits (edits files, asks before other actions), Ask before acting, or Plan (reads and proposes a plan).",
          zh: "Claude Code：自动（由 Claude Code 自己的安全检查决定；Claude Code 不提供自动时，会以操作前询问开始）、自动接受修改（直接修改文件，其他操作先询问）、操作前询问，或计划（只阅读并提出计划）。",
        },
        {
          en: "When Claude Code wants to do something its mode does not allow, it waits for you. Answer from the Dashboard: yes once, yes and don't ask again for that command in this agent, or no with what to do instead. Sending a message while it waits is the same as no, with your message as what to do. In Plan mode, approving the plan switches the agent to accepting edits.",
          zh: "当 Claude Code 想做当前模式不允许的事时，它会等你决定。在 Dashboard 里回答：允许一次、允许并且这个 Agent 不再询问这条命令，或者拒绝并说明怎么做。在它等待时发送消息，等同于拒绝，并把你的消息作为下一步的做法。在计划模式下，批准计划后 Agent 会切换到自动接受修改。",
        },
        {
          en: "Codex works in its sandbox: Workspace write, or Read only, and never asks from the Dashboard. Antigravity works on its own (Auto: its own always-proceed setting, so commands run without asking except what your ask or deny rules in Antigravity cover), accepts edits, or plans. In Accept edits, a command no rule allows waits for you in the Dashboard as with Claude Code: yes once, yes and don't ask again for commands like it in this agent, or no with what to do instead. A deny rule in Antigravity's own settings on the computer still wins.",
          zh: "Codex 在自己的沙箱中工作：可写工作区，或只读，从不在 Dashboard 里请求批准。Antigravity 可以自动执行（自动：用它自己的 always-proceed 设置，命令直接执行，只有你在 Antigravity 里设的询问或拒绝规则会拦下）、自动接受修改，或只做计划。在自动接受修改模式下，没有规则允许的命令会像 Claude Code 一样在 Dashboard 里等你决定：允许一次、允许并且这个 Agent 不再询问类似命令，或者拒绝并说明怎么做。电脑上 Antigravity 自己设置里的拒绝规则仍然优先。",
        },
      ],
    },
  },
  {
    heading: { en: "When an agent stops and needs you", zh: "Agent 停下来需要你处理时" },
    text: {
      en: "An agent stops with a clear reason, never a bare failure, and where one press is enough to go on, its conversation has the button: you never write the task again. When it needs commands allowed on the computer, or has to work in the folder itself, it asks there. When its own subscription reaches its usage limit, the conversation says when the limit resets. If that is within a day, the agent goes on by itself then, unless you choose Don't continue by itself; later than that, choose Continue by itself then. When it is signed out, its account has no credits left, or its plan does not include the agent, sign in, add credits or start another agent. These limits belong to your Claude, ChatGPT or Google account, not to RemoteArc.",
      zh: "Agent 停下时会说明原因，而不是只显示失败；只要按一下就能继续的，对话里就有按钮，不用重写任务。需要允许在这台电脑上运行命令，或需要直接在文件夹里工作时，它会在对话里问你。它自己的订阅达到用量上限时，对话里会写明什么时候恢复：一天以内，到时候 Agent 会自己接着做，不想这样就点“不用自动接着做”；超过一天的，可以点“到时候接着做”。如果是没有登录、账户没有余额，或套餐不包含该 Agent，请登录、充值，或换一个 Agent。这些限制属于你的 Claude、ChatGPT 或 Google 账户，而不是 RemoteArc。",
    },
  },
  {
    heading: { en: "How it stays safe", zh: "如何保证安全" },
    text: {
      en: "Each agent keeps its own safety checks, and RemoteArc adds the computer's.",
      zh: "每个 Agent 保留自己的安全检查，RemoteArc 再加上这台电脑的安全设置。",
    },
    list: {
      items: [
        {
          en: "No agent skips its permission checks. What you allow becomes that agent's own permission rules, and your messages reach it through a file or its input, never on a command line and never through a shell.",
          zh: "没有任何 Agent 会跳过自己的权限检查。你允许的操作会成为该 Agent 自己的权限规则；你的消息通过文件或它的输入传给它，从不出现在命令行中，也从不经过 shell。",
        },
        {
          en: "The agent works in its worktree. Your own checkout is untouched until you merge, and a merge happens only while your checkout is on the branch it started from with nothing uncommitted. A merge that conflicts is undone.",
          zh: "Agent 只在自己的 worktree 中工作，在你合并之前你的工作目录不受影响。只有当你的工作目录仍在起始分支上且没有未提交的改动时才能合并；有冲突的合并会被撤销。",
        },
        {
          en: "Agents start only inside the computer's trusted folders, which you choose under Devices. To use a folder outside them, add it there first: Agent Orchestration never widens them for you.",
          zh: "Agent 只会在这台电脑的可信文件夹中启动，可信文件夹由你在“设备”中选择。要使用其他文件夹，请先在那里添加；Agent 编排不会替你扩大范围。",
        },
        {
          en: "Removing a worktree asks you first, and deletes only that worktree and its branch.",
          zh: "删除 worktree 前会先征求你的确认，并且只删除该 worktree 及其分支。",
        },
      ],
    },
  },
  {
    heading: { en: "Permissions, layer by layer", zh: "权限，逐层说明" },
    text: {
      en: "Each of these layers is checked on its own, and an agent can do only what all of them allow. Agent Orchestration needs the terminal on the computer, so check the layers below it before you trust an agent with a folder.",
      zh: "下面每一层都会单独检查，Agent 只能做所有层都允许的事。Agent 编排需要电脑开启终端，所以在把文件夹交给 Agent 之前，先看看后面几层。",
    },
    figure: "agent-permissions",
    list: {
      ordered: true,
      items: [
        {
          en: "Account and computer: only clients you authorized reach your computers, and you can revoke any client or computer under Devices.",
          zh: "账户和电脑：只有你授权的客户端才能访问你的电脑；你可以在“设备”中撤销任何客户端或电脑。",
        },
        {
          en: "Tools on the computer: Read only, Edit files or Full access (with the terminal), and each tool can be switched on its own. A tool that is off is refused before the request reaches the computer, and the computer checks again before it acts. Agent Orchestration starts each agent as a terminal command, so it needs Full access; with the terminal off, the preflight says so and the agent cannot start.",
          zh: "电脑上的工具：只读、可改文件或完全访问（含终端），每个工具也可以单独开关。关闭的工具在请求到达电脑之前就会被拒绝，电脑在执行前也会再检查一次。Agent 编排用终端命令启动每个 Agent，所以需要“完全访问”；终端关闭时，预检会提示，Agent 也无法启动。",
        },
        {
          en: "Trusted folders: agents start only inside the computer's trusted write locations, and a terminal command's working directory must be inside one. File tools that write outside them ask you first.",
          zh: "可信文件夹：Agent 只会在这台电脑的可信写入位置中启动，终端命令的工作目录也必须在其中。文件工具要写到范围之外时会先询问你。",
        },
        {
          en: "Protected paths and the safety guard: credential locations such as .ssh, .aws, browser profiles and .env files are protected from file tools, and Claude Code agents are told to refuse reading or editing them too, in every mode, through its own file tools and commands such as cat. A command you always allow that runs code, such as python3 or node, can still read them, so allow those only per use. Paths you allowed under Devices stay reachable. Commands that would wipe a drive or the system are refused.",
          zh: "受保护路径和安全防护：.ssh、.aws、浏览器配置和 .env 等凭据位置不允许文件工具访问，Claude Code Agent 在任何模式下也会拒绝用它自己的文件工具或 cat 这类命令读取或修改它们；但你设为“始终允许”的、能运行代码的命令（如 python3、node）仍然可以读到，所以这类命令请只按次允许；你在“设备”中允许的路径不受影响。会清空磁盘或系统的命令会被拒绝。",
        },
        {
          en: "The agent's mode, chosen per agent and per message: Plan for Claude Code and Antigravity, or Read only for Codex, to only read and propose. The agent enforces its own mode; RemoteArc never skips its checks.",
          zh: "Agent 的模式，按 Agent、按消息选择：Claude Code 和 Antigravity 选“计划”，Codex 选“只读”，就只阅读和提出方案。模式由 Agent 自己执行；RemoteArc 从不跳过它的检查。",
        },
        {
          en: "Review before it counts: in its own worktree, an agent's work is a branch you review against the commit it started from. Nothing reaches your checkout until you merge it or open a pull request.",
          zh: "先审阅再生效：在独立 worktree 中，Agent 的工作是一个分支，你可以对照它的起始提交审阅。在你合并或创建 Pull Request 之前，你的工作目录不会有任何变化。",
        },
      ],
    },
    paragraphs: [
      {
        en: "Whose rights an agent has: the RemoteArc Agent runs as the user who installed and signed it in on that computer (on Windows it starts at login for that user and needs no administrator rights), and the agents it starts run as that same user.",
        zh: "Agent 拥有谁的权限：RemoteArc Agent 以在那台电脑上安装并登录它的用户身份运行（在 Windows 上，它在该用户登录时启动，不需要管理员权限），它启动的 Agent 也以同一个用户身份运行。",
      },
      {
        en: "What this is not: trusted folders are not an operating-system sandbox. Once the terminal is on, a command runs with that user's rights and could still reach paths outside the trusted folders. For a hard boundary, run the RemoteArc Agent as a separate, restricted user that can see only the project folders, or on a machine of its own.",
        zh: "这不是什么：可信文件夹不是操作系统级沙箱。终端开启后，命令以该用户的权限运行，仍可能访问可信文件夹之外的路径。需要硬性边界时，用一个只能看到项目文件夹的独立受限用户运行 RemoteArc Agent，或者给它一台单独的机器。",
      },
    ],
    note: {
      en: "To try it safely, start read-only: trust one small test folder, start Claude Code in Plan (or Codex in Read only), ask it to describe the project, and check that git status is clean afterwards. Then start a second agent in its own worktree, ask for a one-line change, and review that diff before you merge anything.",
      zh: "想安全地试用，先从只读开始：只信任一个小的测试文件夹，用“计划”模式启动 Claude Code（或用“只读”启动 Codex），让它介绍这个项目，之后确认 git status 没有变化。然后在独立 worktree 中再启动一个 Agent，让它只改一行，合并前先审阅这个改动。",
    },
  },
  {
    heading: { en: "Plans", zh: "套餐" },
    text: {
      en: "Agent Orchestration runs your agents through Connect, so it is part of Pro and Max. A Free account keeps the agents it ran before; start the Pro or Max trial to run more.",
      zh: "Agent 编排通过 Connect 运行你的 Agent，所以属于 Pro 和 Max。Free 账户仍可查看以前运行过的 Agent；开始 Pro 或 Max 试用即可继续使用。",
    },
    list: {
      items: [
        {
          en: "Pro starts up to five agents in one go and Max up to ten, on one computer or across several. They run as many at once as the plan's background commands allow.",
          zh: "Pro 一次最多启动 5 个 Agent，Max 最多 10 个，可以在一台电脑上，也可以分布到多台电脑；同时运行的数量以套餐的后台命令数为上限。",
        },
        {
          en: "RemoteArc charges nothing per run: the agents use your own Claude, ChatGPT or Google subscription.",
          zh: "RemoteArc 不按次收费：Agent 使用的是你自己的 Claude、ChatGPT 或 Google 订阅。",
        },
      ],
    },
  },
];
