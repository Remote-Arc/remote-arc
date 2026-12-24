import type { DocSection } from "../catalog.js";

export const trustSections: DocSection[] = [
  {
    heading: { en: "See what your AI did", zh: "看看 AI 做了什么" },
    text: {
      en: "Each time an AI uses a computer or an App, RemoteArc notes what kind of step it was, which AI took it, where, when and whether it worked. What was in the request is not logged.",
      zh: "AI 每次使用电脑或应用，RemoteArc 都会记下是哪一类操作、哪个 AI 做的、在哪里、什么时候、有没有成功。请求里的具体内容不会记录。",
    },
    list: {
      items: [
        {
          en: "Overview shows the latest steps under Recent activity.",
          zh: "“概览”的“最近活动”里有最近的几步。",
        },
        {
          en: "Security shows more of them under Recent access, with the ones that failed.",
          zh: "“安全”页的“最近访问”里有更多，失败的也在。",
        },
        {
          en: "Routines shows each run of a routine and its result.",
          zh: "“例程”里有每一次运行和它的结果。",
        },
      ],
    },
  },
  {
    heading: { en: "Ask for something you can open", zh: "要一个能打开看的结果" },
    text: {
      en: "An AI can say that something is done when it is not. For work that matters, ask it to read the result back and to give you a link, a path or a number you can check yourself.",
      zh: "AI 说做完了，不一定真的做完了。重要的事，让它把结果读回来，再给你一个链接、路径或编号，你自己核对。",
    },
    list: {
      items: [
        {
          en: "An email summary: ask which messages it read. It does not prove that every judgment in the summary is right.",
          zh: "邮件摘要：问它读了哪几封。这不能证明摘要里的每个判断都对。",
        },
        {
          en: "A GitHub issue: ask it to open the issue again and compare the title and the text.",
          zh: "GitHub Issue：让它重新打开这个 Issue，核对标题和正文。",
        },
        {
          en: "A deployment: READY means that it was built. Whether the site works needs a look of its own.",
          zh: "部署：READY 说明构建好了。网站能不能用，还要另外看一眼。",
        },
      ],
    },
  },
  {
    heading: { en: "When nobody knows whether it happened", zh: "不确定有没有做成的时候" },
    text: {
      en: "A connection can break after a change was sent and before the answer came back. The change may have happened. RemoteArc then says that the result is unknown and does not send the change again by itself.",
      zh: "改动发出去以后、回应回来之前，连接可能断掉。这时改动可能已经做成了。RemoteArc 会说明结果未知，不会自己再发一次。",
    },
    list: {
      ordered: true,
      items: [
        {
          en: "Look at the file, the issue or the message first.",
          zh: "先看一眼那个文件、Issue 或消息。",
        },
        {
          en: "Repeat the request only if the change is not there.",
          zh: "确定没有改成，再让它重做一次。",
        },
      ],
    },
  },
  {
    heading: { en: "Let a routine check itself", zh: "让例程自己检查" },
    text: {
      en: "A routine can end with a check, such as a test command that has to pass. Say what must be true when you create it. A run whose check fails counts as failed.",
      zh: "例程可以用一项检查收尾，例如一条必须通过的测试命令。创建时说清楚什么才算完成。检查没通过，这次运行就算失败。",
    },
    note: {
      en: "Older conversations may still show an execution receipt. New ones do not have it.",
      zh: "以前的对话里可能还有“执行回执”，新的对话里没有。",
    },
  },
];
