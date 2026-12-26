import type { DocCopy, DocSection } from "../catalog.js";

const copy = (en: string, zh: string): DocCopy => ({ en, zh });

/** /docs/files: what an AI can do with files, and the two ways back. */
export const filesSections: DocSection[] = [
  {
    heading: copy("Read and change files", "读取和修改文件"),
    text: copy(
      "Say which computer and which folder you mean, and what you want. Reading and changing are two permissions: an AI that may read does not get to change anything.",
      "说清楚是哪台电脑、哪个文件夹，以及你要什么。读取和修改是两种权限：能读的 AI，不一定能改。",
    ),
    prompt: copy(
      "In the Documents folder on my laptop, find the newest budget file and tell me what changed since the one before.",
      "在我笔记本电脑的“文稿”文件夹里，找到最新的预算文件，告诉我和上一份比改了什么。",
    ),
    paragraphs: [
      copy(
        "It changes files only in [the folders you trust](/docs/devices#trust-a-folder).",
        "它只能在[你信任的文件夹](/docs/devices#trust-a-folder)里修改文件。",
      ),
    ],
  },
  {
    heading: copy("Undo a change", "撤销一次修改"),
    text: copy(
      "Before an AI edits a file, RemoteArc saves a copy of it on that computer and keeps it for up to 7 days. Ask your AI to undo its last change, or do it yourself:",
      "AI 修改文件之前，RemoteArc 会在那台电脑上先存一份，最多保留 7 天。可以让 AI 撤销它上一次的修改，也可以自己来：",
    ),
    list: {
      ordered: true,
      items: [
        copy(
          "In the Dashboard, open **Devices**, the computer, **Files**, **History**.",
          "在 Dashboard 里打开“设备”、这台电脑、“文件”、“历史”。",
        ),
        copy(
          "Press **Undo** beside the change. A file that the AI created is removed.",
          "在那次修改旁边点“撤销”。如果文件是 AI 新建的，会被移除。",
        ),
      ],
    },
    note: copy(
      "If the file has changed since, RemoteArc says so and leaves it as it is, so newer work is not lost.",
      "如果文件后来又改过，RemoteArc 会说明，并保持原样，不会弄丢新的内容。",
    ),
  },
  {
    heading: copy("Get back what was deleted", "找回删掉的文件"),
    text: copy(
      "When an AI’s command deletes important files, such as documents, photos or code, the computer keeps them for 7 days, up to 5 GB. **Files** lists them with **Restore**.",
      "AI 的命令删掉重要文件时，例如文档、照片或代码，电脑会保留 7 天，最多 5 GB。“文件”页会列出来，点“恢复”就能找回。",
    ),
    list: {
      items: [
        copy(
          "What can be installed or built again, caches and logs are not kept.",
          "能重新安装或重新生成的东西、缓存和日志不会保留。",
        ),
        copy(
          "Add a folder under **What is kept**, and everything an AI deletes in it is kept, whatever kind of file it is.",
          "在“保留哪些文件”里加上一个文件夹，AI 在里面删掉的都会留下来，不管是什么文件。",
        ),
      ],
    },
  },
  {
    heading: copy("What cannot be undone here", "这里撤销不了的"),
    text: copy(
      "Undo knows files on the computer. It cannot take back what a command changed in another way, a deployment, a database, a message that was sent, or anything done in an App or on a website.",
      "撤销只管电脑上的文件。命令用别的方式改动的内容、部署、数据库、已经发出的消息，以及在应用或网站里做的事，都撤销不了。",
    ),
    paragraphs: [
      copy(
        "For work that matters, keep your own backup or use Git.",
        "重要的内容，自己留备份，或者用 Git。",
      ),
    ],
  },
];
