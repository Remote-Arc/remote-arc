/** What a paid plan includes, as the automated emails describe it. The Relay reads
 * these terms from the published catalog when an email is sent, so an email never
 * repeats a seed value or a number that has since changed. */
export type PlanPerks = {
  /** Connect calls a month; null is no cap. */
  callCap: number | null;
  /** Computers the plan pairs; null is no limit. */
  computers: number | null;
  routines: number;
  /** AI model credits a month; 0 when the plan has none. */
  credits: number;
  agentOrchestration: boolean;
  /** Coding agents one Agent Orchestration launch starts together. */
  agentsPerLaunch: number;
  computerUse: boolean;
  appsInRoutines: boolean;
  browserInRoutines: boolean;
  notifications: boolean;
};

/** A plan's perks, and the plan below it that the email compares them with: Free for
 * Pro, Pro for Max. */
export type PlanPerksView = {
  plan: PlanPerks;
  baseline?: { name: string; perks: PlanPerks };
};

type Tr = (en: string, zh: string) => string;
const count = (value: number) => value.toLocaleString("en-US");

/**
 * Checklist lines for a plan. "all" lists everything the plan includes and marks
 * the numbers it raises over the baseline, for a confirmation. "upgrade" lists only
 * what the plan adds over the baseline, for an email that offers it.
 */
export function planPerkItems(
  view: PlanPerksView,
  tr: Tr,
  mode: "all" | "upgrade",
  /** Free still has a slow lane this month, so no cap also means none. */
  slowLane = false,
): string[] {
  const { plan } = view,
    base = view.baseline?.perks,
    name = view.baseline?.name ?? "";
  // A number the plan raises: "(Free: 2)" after it when there is a baseline.
  const more = (value: number | null, before: number | null | undefined) =>
    before !== undefined && before !== null && (value === null || value > before);
  const was = (before: number | null | undefined) =>
    before === undefined || before === null
      ? ""
      : tr(` (${name}: ${count(before)})`, `（${name} 为 ${count(before)}）`);
  // A switch the plan has and the baseline does not.
  const adds = (key: keyof PlanPerks) => plan[key] === true && base?.[key] !== true;
  const show = (raised: boolean, included: boolean) =>
    mode === "all" ? included : raised && included;
  const items: string[] = [];

  if (show(plan.callCap === null && base?.callCap !== null, plan.callCap === null))
    items.push(
      tr("No monthly Connect call cap", "不限每月 Connect 调用次数"),
      ...(slowLane
        ? [tr("No slow lane: agents run at full speed", "没有慢速通道，Agent 全速运行")]
        : []),
    );
  if (show(more(plan.computers, base?.computers), true))
    items.push(
      plan.computers === null
        ? tr("No limit on computers", "不限电脑数量")
        : tr(`Up to ${count(plan.computers)} computers`, `最多 ${count(plan.computers)} 台电脑`) +
            (more(plan.computers, base?.computers) ? was(base?.computers) : ""),
    );
  if (
    show(
      adds("agentOrchestration") ||
        more(plan.agentsPerLaunch, base?.agentOrchestration ? base.agentsPerLaunch : undefined),
      plan.agentOrchestration,
    )
  )
    items.push(
      tr(
        `Agent Orchestration: Claude Code, Codex and Antigravity side by side, up to ${plan.agentsPerLaunch} agents in one launch`,
        `Agent 编排：Claude Code、Codex 和 Antigravity 并行工作，一次最多启动 ${plan.agentsPerLaunch} 个 Agent`,
      ),
    );
  const routineTools =
    plan.appsInRoutines && plan.browserInRoutines
      ? tr(", using Apps and the browser", "，可使用应用和浏览器")
      : plan.appsInRoutines
        ? tr(", using Apps", "，可使用应用")
        : "";
  if (show(more(plan.routines, base?.routines), plan.routines > 0))
    items.push(
      tr(
        `${count(plan.routines)} routines that run on your computers while you are away`,
        `${count(plan.routines)} 个 routine，你不在时也会在电脑上运行`,
      ) +
        routineTools +
        (more(plan.routines, base?.routines) ? was(base?.routines) : ""),
    );
  else if (show(adds("appsInRoutines"), plan.appsInRoutines && plan.routines > 0))
    items.push(tr("Routines can use Apps and the browser", "routine 可以使用应用和浏览器"));
  if (show(adds("notifications"), plan.notifications))
    items.push(
      tr(
        "Slack or webhook alerts when a routine needs you, fails or sends a result",
        "routine 需要你确认、失败或有结果时，通过 Slack 或 webhook 通知你",
      ),
    );
  if (show(adds("computerUse"), plan.computerUse))
    items.push(
      tr(
        "Computer use with Live Desktop: your AI uses the mouse and keyboard for apps with no other way in, and you watch it live or pause it from the Dashboard or your phone",
        "Computer Use 和实时桌面：AI 用鼠标和键盘操作没有其他接入方式的应用，你可以在 Dashboard 或手机上实时看着它，随时暂停",
      ),
    );
  if (show(more(plan.credits, base?.credits ?? 0), plan.credits > 0))
    items.push(
      tr(
        `${count(plan.credits)} AI model credits each month for Arc`,
        `每月 ${count(plan.credits)} AI 模型 Credits，可用于 Arc`,
      ) + (more(plan.credits, base?.credits) && base?.credits ? was(base.credits) : ""),
    );
  return items;
}
