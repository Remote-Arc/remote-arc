import type { DocTopic } from "./catalog.js";
import { startHereSections } from "./guides/start-here.js";
import { architectureSections } from "./guides/architecture.js";
import { trustSections } from "./guides/trust.js";
import { memorySections } from "./guides/memory.js";
import { paymentsSections } from "./guides/payments.js";

const overview: DocTopic = {
  slug: "start-here",
  group: "start",
  title: { en: "How RemoteArc gets work done", zh: "RemoteArc 如何完成工作" },
  description: {
    en: "Start with an outcome. Connect your tools, reuse a skill and keep the result with the work.",
    zh: "从目标出发，连接工具、复用技能，让结果随工作保留。",
  },
  sections: startHereSections,
  links: [
    ["/docs/arc", "Arc workspace", "Arc 工作空间"],
    ["/docs/apps", "Connect Apps", "连接 Apps"],
    ["/docs/tasks", "Tasks and routines", "任务与例程"],
    ["/docs/architecture", "Technical architecture", "技术架构"],
    ["/docs/trust", "Check what was done", "核对做了什么"],
  ],
};

const architecture: DocTopic = {
  slug: "architecture",
  group: "understand",
  title: { en: "Platform architecture", zh: "平台技术架构" },
  description: {
    en: "How models, the Arc runtime, Apps, persistent tasks and device execution cooperate.",
    zh: "模型、Arc 运行时、Apps、持久任务和设备执行如何协作。",
  },
  sections: architectureSections,
  links: [
    ["/docs/start-here", "User guide", "用户指南"],
    ["/docs/security", "Security controls", "安全控制"],
    ["/docs/engineering-architecture", "Engineering reference", "工程参考"],
  ],
};

const trust: DocTopic = {
  slug: "trust",
  group: "understand",
  title: {
    en: "Check what was done",
    zh: "核对做了什么",
  },
  description: {
    en: "Where to see what your AI did, and what to do when a result is not certain.",
    zh: "在哪里看 AI 做了什么，结果不确定时怎么办。",
  },
  sections: trustSections,
  links: [
    ["/docs/skills", "Reusable handbooks", "可复用任务手册"],
    ["/docs/architecture", "Technical architecture", "技术架构"],
    ["/docs/feature-map", "Feature map and regressions", "功能地图与回归路径"],
  ],
};
const payments: DocTopic = {
  slug: "payments",
  group: "understand",
  title: { en: "Payments and plans", zh: "付款与套餐" },
  description: {
    en: "Get a trial or a payment through, and change or end your plan.",
    zh: "让试用或付款顺利完成，也能随时换套餐或停止续费。",
  },
  sections: paymentsSections,
};
const memory: DocTopic = {
  slug: "memory",
  group: "understand",
  title: { en: "Context and memory", zh: "上下文与记忆" },
  description: {
    en: "What Arc remembers, where it is stored and how you control it.",
    zh: "Arc 记住什么、保存在哪里，以及你如何控制。",
  },
  sections: memorySections,
  links: [
    ["/docs/architecture", "Platform architecture", "平台架构"],
    ["/privacy", "Privacy policy", "隐私政策"],
  ],
};

export function platformDocTopics(existing: DocTopic[]): DocTopic[] {
  return [
    overview,
    ...existing.map((topic) => (topic.slug === "architecture" ? architecture : topic)),
    trust,
    payments,
    memory,
  ];
}
