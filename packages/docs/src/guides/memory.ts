import type { DocSection } from "../catalog.js";

export const memorySections: DocSection[] = [
  {
    heading: { en: "What Arc remembers", zh: "Arc 会记住什么" },
    text: {
      en: "Arc remembers what stays true about you: what the names you use mean, what you are working on, and how you like things done. You do not have to ask. It also keeps what you confirm when it guesses right.",
      zh: "Arc 会记住关于你的、长期不变的事：你说的简称指什么、你在做什么、你喜欢怎么做事。不用你特意交代。它猜对了、你点头的，也会记住。",
    },
    list: {
      items: [
        {
          en: "One matter is one note. When something changes, Arc changes the note it has.",
          zh: "一件事只有一条。事情变了，Arc 就改原来那条。",
        },
        {
          en: "Not kept: passwords, links, email addresses, phone, card, account and identity numbers, things that matter only to the task at hand, and anything about health, religion or politics.",
          zh: "不会记的：密码、网址、邮箱、电话、银行卡号、账号和证件号码，只和手头这件事有关的内容，以及健康、宗教、政治这类信息。",
        },
        {
          en: "What Arc remembers never counts as your permission. It does not send, pay, delete or publish anything because of a note.",
          zh: "记住的内容不算你的同意。Arc 不会因为记住了什么，就自己去发送、付款、删除或发布。",
        },
        {
          en: "After Arc has read a web page, a mail or a file in a chat, it keeps by itself only what you said or confirmed there. Anything else is a question under its answer, and is kept only if you choose Remember.",
          zh: "Arc 在一个对话里读过网页、邮件或文件之后，只会自己记下你说过或点过头的事。其余的会在回答下面问你，你点“记住”才会记。",
        },
        {
          en: "Routines and Arc’s friends cannot change what Arc remembers.",
          zh: "例程和 Arc 的伙伴都不能改动记忆。",
        },
      ],
    },
  },
  {
    heading: { en: "See it in the chat, and undo it", zh: "在对话里看到，也能撤销" },
    text: {
      en: "When Arc remembers, updates or forgets something, a small grey line under its answer says so. Choose Undo to take it back, or the line itself to see everything Arc remembers. A question that you leave alone changes nothing, and Arc does not ask it again in that chat.",
      zh: "Arc 记住、更新或忘记一件事时，回答下面会有一行灰色小字。点“撤销”就能取消，点那行字可以看到 Arc 记住的全部内容。如果是在问你，不理它就什么都不会改，这个对话里也不会再问。",
    },
    paragraphs: [
      {
        en: "To make Arc forget something, tell it so in your own words, such as “that’s over now” or “forget where I live”.",
        zh: "想让 Arc 忘掉某件事，用自己的话说就行，比如“那件事不做了”或“别记我住哪儿”。",
      },
    ],
  },
  {
    heading: { en: "See, edit and delete", zh: "查看、修改与删除" },
    text: {
      en: "Settings → Arc → Memory lists everything. In the desktop app it is the memory group in Settings → Arc, and in the phone app Settings → Arc → Memory. You can add, edit or remove a note, open the chat it came from, forget everything, or turn memory off.",
      zh: "设置 → Arc → 记忆里有全部内容。电脑 App 在设置 → Arc 的记忆一组，手机 App 在设置 → Arc → 记忆。你可以添加、修改或删除一条，打开它来自的对话，全部忘掉，或关闭记忆。",
    },
    paragraphs: [
      {
        en: "While memory is off, Arc uses nothing from it and adds nothing. Your notes stay until you remove them. Forgetting everything does not delete your chats, and deleting a note does not delete the original data in a connected App.",
        zh: "关闭之后，Arc 不会用到记忆，也不会再添加，已有的内容会留着，直到你删除。全部忘掉不会删除对话；删除一条记忆，也不会删除已连接应用里的原始数据。",
      },
    ],
    note: {
      en: "Do not store passwords or API keys in memory.",
      zh: "不要在记忆中保存密码或 API Key。",
    },
  },
  {
    heading: { en: "How it is used", zh: "记忆怎么用" },
    text: {
      en: "A short part about you goes with every message you send Arc, by text or by voice. Of the rest, only what your request is about is looked up. A friend of Arc’s is told how you like things done, and nothing else.",
      zh: "你每次和 Arc 说话，打字或语音，都会带上关于你的一小段。其余的只取和这次请求有关的。Arc 的伙伴只会知道你喜欢怎么做事，别的不会告诉它。",
    },
    paragraphs: [
      {
        en: "Arc keeps up to 100 notes and short recaps of recent work, encrypted in your account. It does not use the memory of your ChatGPT or Claude account. What a request needs is sent to the API of the model you chose, under that provider’s terms.",
        zh: "Arc 最多保留 100 条，加上近期工作的简短回顾，都加密存在你的账号里，不使用你 ChatGPT 或 Claude 账号里的记忆。请求需要的部分会发送给你所选模型的 API，并受该服务商的条款约束。",
      },
      {
        en: "Whether a computer is online always comes from its live connection, not from memory.",
        zh: "电脑是否在线，始终以它的实时连接为准，不看记忆。",
      },
    ],
  },
  {
    heading: { en: "Within one conversation", zh: "同一对话内" },
    text: {
      en: "Arc saves the messages and results of a conversation in your account. For each new step, a bounded selection of goals, results and connections is passed to the model, not the entire history.",
      zh: "Arc 把对话中的消息和结果保存在你的账号里。每一步只会把有限的目标、结果和连接交给模型，而不是整段历史。",
    },
    paragraphs: [
      {
        en: "Very long conversations are shortened. When a detail matters, name the exact file, issue or goal again rather than relying on something said much earlier.",
        zh: "很长的对话会被缩短。如果某个细节很重要，请再次指明具体的文件、Issue 或目标，而不要依赖很久以前说过的话。",
      },
      {
        en: "Results such as a list of repositories may be reused for a short time. An App action still checks its account’s current permissions when it runs.",
        zh: "仓库列表这类结果可以短时间复用；应用动作在执行时仍会检查账号当前的权限。",
      },
    ],
  },
];
