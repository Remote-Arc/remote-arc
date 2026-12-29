import type { DocCopy, DocSection } from "../catalog.js";

const copy = (en: string, zh: string): DocCopy => ({ en, zh });

export const agentLeadSections: DocSection[] = [
  {
    heading: copy("What an Agent Lead does", "Agent 管家做什么"),
    text: copy(
      "An Agent Lead is one agent that leads the others. You tell it what you want, it plans the work, opens agents on the AI plan and the computer that fit, checks what they bring back and tells you the result. It is an agent like any other: small things it does itself. Agents is in beta.",
      "Agent 管家是一个带着其他 Agent 干活的 Agent。你告诉它想要什么，它来安排计划，在合适的 AI 套餐和电脑上开出 Agent，检查它们交回来的东西，再把结果告诉你。它自己也是一个普通的 Agent，小事会直接做掉。Agents 目前处于 Beta 阶段。",
    ),
  },
  {
    heading: copy("Why we made it", "为什么做 Agent 管家"),
    text: copy(
      "We believe agents should do the heavy lifting for you, and that includes managing the other agents. Attention is all you need, and yours is limited. When every agent waits for your next word, you become the one who does the managing.",
      "我们相信，重活应该由 Agent 来扛，管好其他 Agent 也算在内。Attention is all you need，而你的精力是有限的。每个 Agent 都等你下一句话，管人的活就又回到了你身上。",
    ),
    paragraphs: [
      copy(
        "So we took a step forward: you talk to one agent, and it decides who does what. You do not have to arrange every step by hand. When you want to, [Agent Orchestration](/docs/agent-orchestration) is still here for you, and both show the same agents.",
        "所以我们往前走了一步：你只跟一个 Agent 说话，由它决定谁做什么，不用你一步步手动安排。想自己安排的时候，[Agent 编排](/docs/agent-orchestration)也一直都在，两边看到的是同一批 Agent。",
      ),
    ],
  },
  {
    heading: copy("Start with one sentence", "从一句话开始"),
    text: copy(
      "You need a paired computer with Full access, and a coding agent that is installed and signed in there.",
      "需要一台已配对并选择“完全访问”的电脑，上面装好并登录了一个编程 Agent。",
    ),
    list: {
      ordered: true,
      items: [
        copy(
          "In the Dashboard, open **Agents**, then **Agent Lead**.",
          "在 Dashboard 打开 **Agents**，再打开 **Agent 管家**。",
        ),
        copy(
          "Choose the AI that leads, its computer and the project folder. A strong model leads best.",
          "选好由哪家 AI 来带、在哪台电脑上、项目在哪个文件夹。模型越强，带得越好。",
        ),
        copy(
          "Say what you want, in your own words. Pictures work too.",
          "用自己的话说出想要什么，也可以发图片。",
        ),
        copy(
          "Read its plan. Agree, or say what should be different. Then it opens the agents.",
          "看它的计划，同意，或者告诉它哪里要改。之后它才会开出 Agent。",
        ),
      ],
    },
  },
  {
    heading: copy("What you no longer have to design", "这些不用你来设计了"),
    text: copy(
      "Several agents on one project raise the same questions every time. This is how Agent Lead answers them.",
      "一个项目里有好几个 Agent，总会碰到同样的问题。Agent 管家是这样处理的：",
    ),
    table: {
      head: [copy("The question", "问题"), copy("With Agent Lead", "Agent 管家怎么做")],
      rows: [
        [
          copy("Who stays, and who is there for one job?", "哪些长期留着，哪些只做一次？"),
          copy(
            "The lead decides, and shows you the plan first. An agent that is done makes room for the next one, and its changes are kept.",
            "由管家决定，并先给你看计划。做完的 Agent 会让出位置，它的改动会保留。",
          ),
        ],
        [
          copy("How much does each agent need to know?", "每个 Agent 要知道多少？"),
          copy(
            "It gets a task that stands on its own and its own copy of the project. When something is unclear, it asks the lead.",
            "它会拿到一份单独就能看懂的任务，和自己的一份项目副本。哪里不清楚，就去问管家。",
          ),
        ],
        [
          copy("How is that different from a subagent?", "和 sub agent 有什么区别？"),
          copy(
            "It can be another company's AI on another computer, it keeps its own conversation, and you can write to it yourself.",
            "它可以是另一家的 AI、在另一台电脑上，有自己的对话，你也可以直接给它发消息。",
          ),
        ],
        [
          copy("Who reports to whom?", "谁听谁的，谁能跟谁说话？"),
          copy(
            "Agents report to the one that opened them, and messages go both ways. Agents of one team also write to each other.",
            "Agent 向开它的那一个汇报，双方都能发消息。同一个团队里的 Agent 也会互相沟通。",
          ),
        ],
        [
          copy("Does the lead wait while others work?", "派完活，管家是不是干等着？"),
          copy(
            "No. It goes on with its own part, and messages from you and its agents reach it while it works. Some AIs, such as Antigravity, read them when their current turn ends.",
            "不会。它会继续做自己的那部分，你和 Agent 发来的消息在它工作时就能送到。有些 AI（比如 Antigravity）要等当前这一轮结束才会读到。",
          ),
        ],
        [
          copy("How many agents do I have to follow?", "我要盯着几个 Agent？"),
          copy(
            "One. You talk to the lead, and you are notified when it needs you, when the work is done or when something is stuck.",
            "一个。你只跟管家说话；需要你决定、做完了或者卡住了，才会通知你。",
          ),
        ],
        [
          copy("What if I have two different jobs?", "同时有两件不同的事怎么办？"),
          copy(
            "Open a second lead. Each has its own team and its own notes.",
            "再开一个管家。每个管家有自己的团队和自己的笔记。",
          ),
        ],
        [
          copy("What if an AI plan is used up?", "某个 AI 套餐的额度用完了怎么办？"),
          copy(
            "Another AI you have there can go on in its place, for an agent and for the lead, with what was said before.",
            "你在那里的另一家 AI 可以接着做，员工和管家都可以，之前说过的话也会带过去。",
          ),
        ],
        [
          copy("What happens to what was learned?", "学到的东西会留下来吗？"),
          copy(
            "The lead keeps your rules and decisions in its notes. It gets them back when a long conversation is shortened, and so does an AI that takes over. You can read and change them.",
            "管家会把你的规则和决定记进笔记。对话太长被压缩之后，或者换了一家 AI 接手，笔记都会带上。你可以查看和修改。",
          ),
        ],
      ],
    },
  },
  {
    heading: copy("What it uses", "它用的是什么"),
    text: copy(
      "Agents run on the AI plans you already have, on your own computers. What an agent may do on a computer follows what you chose for it in [Devices](/docs/devices).",
      "Agent 用的是你已有的 AI 套餐，运行在你自己的电脑上。它在每台电脑上能做什么，以你在[设备](/docs/devices)里的选择为准。",
    ),
  },
];
