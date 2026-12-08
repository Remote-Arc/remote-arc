import { AI_CLIENT_NAME_MATCH } from "./ai-client-names.js";
import { PLAN_IDS } from "./index.js";
import {
  AGENT_INSTALL_COMMANDS,
  EMAIL_ACCENT,
  EMAIL_AI_CLIENTS,
  EMAIL_ART_ORIGIN,
  EMAIL_MARK,
  emailChecklist,
  emailCompare,
  emailFacts,
  emailLabel,
  emailParagraph,
  emailSteps,
  emailStepsText,
  emailTimeline,
  escapeHtml,
  renderEmailShell,
  type EmailStep,
} from "./email-layout.js";
import { planPerkItems, type PlanPerksView } from "./lifecycle-email-perks.js";

/** Lifecycle emails on the shared layout, in one language per email: the
 * account's locale, or English when it is unknown. Every dynamic value is
 * escaped; links are fixed product routes. */
export type LifecycleKind =
  | "welcome"
  | "setup_reminder"
  | "pro_trial_started"
  | "free_allowance_near"
  | "free_allowance_used"
  | "checkout_reminder"
  | "trial_ended"
  | "payment_failed"
  | "plan_started";

export type LifecycleContent = {
  kind: LifecycleKind;
  locale: "en" | "zh";
  freeCalls: number | null;
  slowLaneCallsPerMinute: number;
  /** False from December 2026: past the Free allowance every call pauses until the
   * monthly reset, with no slow lane. */
  slowLane: boolean;
  /** The paid plan's monthly price (Pro, PLAN_IDS.pro), when the catalog has one. */
  unlimitedCents: number | null;
  trialEndsAt?: string;
  /** Pro trial started: the trial's own terms. Welcome, Free allowance used and the
   * checkout reminder: the trial this account can start now, absent when it cannot. */
  proTrial?: { days: number; credits: number };
  /** Free allowance near and used: when this month's allowance comes back. */
  allowanceResetsAt?: string;
  /** Free allowance near: the calls used so far this month, out of `freeCalls`. */
  allowanceUsedCalls?: number;
  /** Trial ended: what Arc did during the trial. `credits` is already formatted. */
  trialUsage?: { runs: number; credits: string };
  /** Payment failed: the amount declined, and how long the plan stays while it is retried. */
  payment?: { amountCents: number; graceDays: number };
  plan?: {
    id: string;
    label: string;
    cents: number;
    periodEnd: string | null;
    /** Absent on confirmations queued before yearly billing: monthly. */
    interval?: "month" | "year";
    /** Monthly Credits the plan includes; 0 for Connect-only versions. */
    credits?: number;
    /** Paid once for one period; it ends instead of renewing. */
    prepaid?: boolean;
  };
  /** What the plan includes, from the published catalog when the email is sent. Plan
   * confirmations, the trial confirmation, the checkout reminder and trial ended: the
   * plan itself, compared with the plan below it. Welcome and the Free allowance
   * emails: Pro, compared with Free. Absent when the catalog could not be read. */
  perks?: PlanPerksView;
  /** Welcome and setup reminder: how far setup has got when it is sent. Absent means nothing is done yet. */
  setup?: LifecycleSetup;
  /** `site` is the website origin; guides are linked from it in the email's language. */
  links: { site: string; checkout: string; billing: string; unsubscribe: string | null };
};

/** How each AI client with a setup guide names itself when it registers. */
const CLIENT_NAME_MATCH = AI_CLIENT_NAME_MATCH;
const AI_CLIENTS = EMAIL_AI_CLIENTS.map((client) => ({
  ...client,
  match: CLIENT_NAME_MATCH[client.slug],
}));
export type AiClientSlug = (typeof EMAIL_AI_CLIENTS)[number]["slug"];
export type LifecycleSetup = {
  /** The connected AI client, "other" for an unknown one, or null before any connects. */
  aiClient: AiClientSlug | "other" | null;
  computerPaired: boolean;
};
/** OAuth client names are chosen by whoever registers the client, so an email
 * never repeats one: it either names a client we know or says "your AI". */
export const aiClientFromName = (name: string): AiClientSlug | "other" =>
  AI_CLIENTS.find((client) => client.match.test(name))?.slug ?? "other";

/** Sample setup states for previewing the welcome email and setup reminder in the admin console. */
export const WELCOME_PREVIEW_SETUPS = {
  new: { aiClient: null, computerPaired: false },
  connected: { aiClient: "chatgpt", computerPaired: false },
  paired: { aiClient: null, computerPaired: true },
  ready: { aiClient: "chatgpt", computerPaired: true },
} as const satisfies Record<string, LifecycleSetup>;
export type WelcomePreviewSetup = keyof typeof WELCOME_PREVIEW_SETUPS;
export const isWelcomePreviewSetup = (value: unknown): value is WelcomePreviewSetup =>
  typeof value === "string" && Object.hasOwn(WELCOME_PREVIEW_SETUPS, value);
/** The emails that follow setup progress. The reminder is never sent once setup is done. */
export const setupPreviewsFor = (kind: LifecycleKind): readonly WelcomePreviewSetup[] =>
  kind === "welcome"
    ? ["new", "connected", "paired", "ready"]
    : kind === "setup_reminder"
      ? ["new", "connected", "paired"]
      : [];

const art = (name: string) => EMAIL_ART_ORIGIN + name;

const dollars = (cents: number) =>
  "US$" + (cents % 100 === 0 ? String(cents / 100) : (cents / 100).toFixed(2));

type Stage = { label: string; value: string; state: "done" | "current" | "next" };
type Option = { name: string; price: string; items: string[]; badge?: string; highlight?: boolean };
type Card = EmailStep;
/** A block after the opening paragraphs, with an optional small heading. */
type Section = { label?: string } & (
  | { type: "paragraph"; text: string }
  | { type: "facts"; rows: { label: string; value: string }[] }
  | { type: "cards"; cards: Card[] }
  | { type: "timeline"; stages: Stage[] }
  | { type: "compare"; options: Option[] }
  | { type: "checklist"; items: string[] }
);
type Copy = {
  subject: string;
  preheader: string;
  eyebrow: string;
  headline: string;
  /** One line under the headline, on the dark header. */
  intro: string;
  /** Artwork file in the website's /email-art/ folder. */
  hero: string;
  paragraphs: string[];
  sections: Section[];
  cta: { href: string; label: string };
};

function copy(content: LifecycleContent): Copy {
  const zh = content.locale === "zh",
    tr = (en: string, cn: string) => (zh ? cn : en);
  const { slowLaneCallsPerMinute: perMinute } = content;
  const calls = content.freeCalls === null ? null : content.freeCalls.toLocaleString("en-US");
  const price = content.unlimitedCents;
  const date = (iso: string) => {
    const value = new Date(iso);
    return Number.isNaN(value.getTime())
      ? iso
      : new Intl.DateTimeFormat(zh ? "zh-CN" : "en-US", {
          timeZone: "UTC",
          year: "numeric",
          month: zh ? "long" : "short",
          day: "numeric",
        }).format(value);
  };
  const checkout = content.slowLane
    ? { href: content.links.checkout, label: tr("Keep full speed", "保持全速") }
    : { href: content.links.checkout, label: tr("Keep your agents working", "让 Agent 继续工作") };
  const slowLane = tr(`Slow lane, ${perMinute} calls a minute`, `慢速通道，每分钟 ${perMinute} 次`);
  // Pro and its trial no longer contrast with a slow lane once Free has none.
  const noSlowLane = content.slowLane ? tr(" and no slow lane", "，也没有慢速通道") : "";
  const proPrice =
    price === null
      ? null
      : tr(
          `${dollars(price)}/month, about ${dollars(Math.round(price / 30))} a day`,
          `${dollars(price)}/月，约每天 ${dollars(Math.round(price / 30))}`,
        );
  const trialEnd = content.trialEndsAt ? date(content.trialEndsAt) : null;
  // Published terms, when the catalog was read: everything the plan includes, or
  // only what Pro adds over Free for an email that offers it.
  const included = content.perks ? planPerkItems(content.perks, tr, "all", content.slowLane) : [],
    proAdds = content.perks ? planPerkItems(content.perks, tr, "upgrade", content.slowLane) : [];
  const creditsName = tr("AI model credits", "AI 模型 Credits");
  // Website pages in the email's language: every page linked here has a /zh version.
  const page = (path: string) => content.links.site + (zh ? "/zh" : "") + path;

  // Setup progress, for the welcome email and the setup reminder: steps already
  // done are ticked off, so the email leads with what is left.
  const setup = content.setup ?? { aiClient: null, computerPaired: false };
  const connected = setup.aiClient !== null,
    paired = setup.computerPaired,
    ready = connected && paired;
  const known = AI_CLIENTS.find((client) => client.slug === setup.aiClient)?.name;
  const aiTitle = known ?? tr("Your AI", "你的 AI"),
    aiInline = known ?? tr("your AI", "你的 AI");
  const done = art("icon-done.png");
  const connectStep: Card = connected
    ? {
        title: tr(`${aiTitle} is connected`, `${aiTitle} 已连接`),
        body: tr(
          `Remote Arc is already added to ${aiInline}.`,
          `${aiTitle} 里已经添加好 Remote Arc。`,
        ),
        icon: done,
      }
    : {
        title: tr("Connect your AI", "连接你的 AI"),
        body: tr(
          "Pick the AI you use to open its step-by-step setup guide.",
          "选择你在用的 AI，打开对应的分步设置教程。",
        ),
        icon: art("icon-connect.png"),
        logos: AI_CLIENTS.map((client) => ({
          label: client.name,
          href: page("/install/" + client.slug),
          src: art("client-" + client.slug + ".png"),
        })),
        link: { label: tr("All setup guides", "查看全部设置教程"), href: page("/connect-ai") },
      };
  const computerStep: Card = paired
    ? {
        title: tr("Your computer is paired", "电脑已配对"),
        body: tr(
          "The Agent is installed and linked to your account.",
          "Agent 已安装并关联到你的账号。",
        ),
        icon: done,
      }
    : {
        title: tr("Install the Agent on your computer", "在电脑上安装 Agent"),
        body: tr(
          "Run one command in a terminal. It starts the Agent; then approve the pairing in your account.",
          "在终端运行一条命令，会启动 Agent，然后在账号中确认配对。",
        ),
        icon: art("icon-computer.png"),
        commands: [
          // install.sh needs no Node.js and starts the Agent after a first install.
          {
            label: tr("macOS, Linux or WSL, no Node.js", "macOS、Linux 或 WSL，无需 Node.js"),
            command: AGENT_INSTALL_COMMANDS.script,
          },
          {
            label: tr(
              "Windows, or any computer with Node.js 20+",
              "Windows，或已安装 Node.js 20+ 的电脑",
            ),
            command: AGENT_INSTALL_COMMANDS.npx,
          },
        ],
        link: {
          label: tr(
            "Or download it for macOS, Windows or Linux",
            "也可以下载 macOS、Windows 或 Linux 版",
          ),
          href: page("/downloads"),
        },
      };
  switch (content.kind) {
    case "welcome": {
      const workStep: Card = {
        title: tr("Ask for real work", "交给它真正的工作"),
        body: ready
          ? tr(
              `Open ${aiInline} and ask for something on your computer: files, terminal, browser or apps.`,
              `打开 ${aiTitle}，让它在你的电脑上处理文件、终端、浏览器或应用。`,
            )
          : tr(
              "Files, terminal, browser and apps, within the permissions you set.",
              "文件、终端、浏览器与应用，都在你设定的权限内执行。",
            ),
        icon: art("icon-work.png"),
      };
      const left = (connected ? 0 : 1) + (paired ? 0 : 1);
      return {
        subject: tr("Welcome to Remote Arc", "欢迎使用 Remote Arc"),
        preheader: ready
          ? tr("You are all set. Here is what to try first.", "一切就绪，看看可以先让它做什么。")
          : connected
            ? tr("One step left: install the Agent.", "只差一步：安装 Agent。")
            : tr(
                "Let the AI you already use work on your own computers.",
                "让你已经在用的 AI 在自己的电脑上干活。",
              ),
        eyebrow: tr("Welcome", "欢迎"),
        headline: ready
          ? tr("You are all set", "一切就绪")
          : connected
            ? tr(
                `${aiTitle} is connected. Add a computer next`,
                `${aiTitle} 已连接，下一步添加电脑`,
              )
            : paired
              ? tr("Your computer is ready. Connect your AI next", "电脑已就绪，下一步连接你的 AI")
              : tr("Your AI, on your own computers", "让你的 AI 在自己的电脑上干活"),
        intro: ready
          ? tr(
              `${aiTitle} can now work on your computer.`,
              `${aiTitle} 现在可以在你的电脑上干活了。`,
            )
          : connected
            ? tr(
                `Install the Agent so ${aiInline} can work on your computer.`,
                `安装 Agent 后，${aiTitle} 就能在你的电脑上干活。`,
              )
            : tr(
                "ChatGPT, Claude, Gemini or Cursor, working on your computers, apps and browser.",
                "ChatGPT、Claude、Gemini 或 Cursor，直接在你的电脑、应用和浏览器上工作。",
              ),
        hero: "welcome-hero.png",
        paragraphs: [
          tr(
            "Remote Arc lets the AI you already use work on your computers, apps and browser, with permissions you control.",
            "Remote Arc 让你已经在用的 AI 在你的电脑、应用和浏览器上干活，权限始终由你掌控。",
          ),
        ],
        sections: [
          {
            label: ready
              ? tr("Setup complete", "设置完成")
              : left === 2
                ? tr("Get started in three steps", "三步开始")
                : tr("One step left", "只差一步"),
            type: "cards",
            cards: [connectStep, computerStep, workStep],
          },
          {
            label: tr("How Free works", "Free 套餐怎么用"),
            type: "paragraph",
            text:
              (calls
                ? tr(
                    `Free includes ${calls} Connect calls a month. `,
                    `Free 每月包含 ${calls} 次 Connect 调用。`,
                  )
                : "") +
              (content.slowLane
                ? tr(
                    `If you run out, tools that only read keep working at ${perMinute} calls a minute until the monthly reset; calls that change files, run commands or act in an App pause.`,
                    `用完后，只读取的工具会以每分钟 ${perMinute} 次继续运行，直到月度重置；修改文件、运行命令或在应用中操作的调用会暂停。`,
                  )
                : tr(
                    "If you run out, your AI's Remote Arc calls pause until the monthly reset.",
                    "用完后，AI 的 Remote Arc 调用会暂停，直到月度重置。",
                  )) +
              (content.proTrial
                ? tr(
                    ` To stay at full speed, try Pro free for ${content.proTrial.days} days.`,
                    `想一直保持全速，可以免费试用 Pro ${content.proTrial.days} 天。`,
                  )
                : tr(
                    " Pro keeps your agents at full speed all month.",
                    "Pro 可让你的 Agent 整月保持全速。",
                  )),
          },
          {
            type: "timeline",
            stages: [
              ...(calls
                ? [
                    {
                      label: tr("Every month", "每月"),
                      value: tr(`${calls} calls`, `${calls} 次调用`),
                      state: "current" as const,
                    },
                  ]
                : []),
              {
                label: tr("If you run out", "用完后"),
                value: content.slowLane
                  ? tr(`Read-only, ${perMinute} calls a minute`, `仅读取，每分钟 ${perMinute} 次`)
                  : tr("Calls pause", "调用暂停"),
                state: "next",
              },
              {
                label: tr("Monthly reset", "月度重置"),
                value: tr("Allowance back", "额度恢复"),
                state: "next",
              },
            ],
          },
          // What Pro adds over Free, from the published terms; the setup steps above
          // stay the email's purpose and its button.
          ...(proAdds.length
            ? [
                {
                  label: content.proTrial
                    ? tr(
                        `What Pro adds, free for ${content.proTrial.days} days`,
                        `Pro 还能做什么（可免费试用 ${content.proTrial.days} 天）`,
                      )
                    : tr("What Pro adds", "Pro 还能做什么"),
                  type: "checklist" as const,
                  items: proAdds,
                },
              ]
            : []),
        ],
        // The button is the next step left: connect, install, or ideas once both are done.
        cta: ready
          ? { href: page("/use-cases"), label: tr("Ideas to try", "看看可以做什么") }
          : connected
            ? { href: page("/downloads"), label: tr("Install the Agent", "安装 Agent") }
            : { href: page("/connect-ai"), label: tr("Connect your AI", "连接你的 AI") },
      };
    }
    case "setup_reminder": {
      // Only sent while something is left; a computer comes first, since an AI
      // client needs one to work on.
      const next = paired
        ? { href: page("/connect-ai"), label: tr("Connect your AI", "连接你的 AI") }
        : { href: page("/downloads"), label: tr("Install the Agent", "安装 Agent") };
      return {
        subject: paired
          ? tr("Your computer is ready. Connect your AI", "电脑已就绪，连接你的 AI 吧")
          : connected
            ? tr(`Add a computer for ${aiInline} to work on`, `给 ${aiTitle} 添加一台电脑`)
            : tr("Your computer is one command away", "只差一条命令，就能接入你的电脑"),
        preheader: paired
          ? tr(
              "One step left: add Remote Arc to the AI you use.",
              "只差一步：在你常用的 AI 里添加 Remote Arc。",
            )
          : tr(
              "Install the Agent and approve the pairing. It takes about a minute.",
              "安装 Agent 并确认配对，大约一分钟。",
            ),
        eyebrow: tr("Finish setup", "完成设置"),
        headline: paired
          ? tr("Your computer is ready. Connect your AI next", "电脑已就绪，下一步连接你的 AI")
          : connected
            ? tr(
                `${aiTitle} is connected. Add a computer next`,
                `${aiTitle} 已连接，下一步添加电脑`,
              )
            : tr("Pair a computer to get started", "配对一台电脑，就可以开始了"),
        intro: paired
          ? tr(
              "Add Remote Arc to the AI you use and sign in. There is no need to pair again.",
              "在你常用的 AI 里添加 Remote Arc 并登录，无需再次配对。",
            )
          : tr(
              "One command installs the Agent, then your AI can work on that computer.",
              "一条命令安装 Agent，你的 AI 就能在那台电脑上干活。",
            ),
        hero: "welcome-hero.png",
        paragraphs: [
          tr(
            "Your Remote Arc account is ready, but setup is not finished yet. The step below usually takes about a minute.",
            "你的 Remote Arc 账号已经开好，但设置还没完成。下面这一步通常一分钟左右就能完成。",
          ),
        ],
        sections: [
          {
            label: tr("Where you are", "当前进度"),
            type: "cards",
            cards: [computerStep, connectStep],
          },
          {
            type: "paragraph",
            text: tr(
              "Stuck somewhere? Reply with your operating system and the step where you stopped, and we will help you finish.",
              "卡在哪一步了？直接回复你的操作系统和卡住的步骤，我们帮你完成。",
            ),
          },
        ],
        cta: next,
      };
    }
    case "pro_trial_started": {
      // Sent when a card-backed trial starts, for the plan and billing period it is
      // on when sent. It is the only email before the first charge, so it says when
      // that charge comes and how to cancel, which happens only in billing settings.
      const name = content.plan?.label || "Pro",
        cents = content.plan ? content.plan.cents : price,
        yearly = content.plan?.interval === "year",
        credits = content.proTrial?.credits ?? 0,
        charge =
          cents === null || cents === undefined
            ? null
            : yearly
              ? tr(`${dollars(cents)}/year`, `${dollars(cents)}/年`)
              : tr(`${dollars(cents)}/month`, `${dollars(cents)}/月`);
      return {
        subject: tr(`Your ${name} trial has started`, `你的 ${name} 试用已开始`),
        preheader: trialEnd
          ? tr(
              `Nothing is charged before ${trialEnd}. Cancel any time before then in billing settings.`,
              `${trialEnd} 前不会扣费，在此之前可随时在账单设置中取消。`,
            )
          : tr(
              "Nothing is charged during the trial. Cancel any time in billing settings.",
              "试用期间不会扣费，可随时在账单设置中取消。",
            ),
        eyebrow: tr(`${name} trial`, `${name} 试用`),
        headline: tr(`${name} is on: your trial has started`, `${name} 已开通，试用已开始`),
        intro: trialEnd
          ? tr(
              `Your trial runs until ${trialEnd} (UTC), with nothing charged until then.`,
              `试用至 ${trialEnd}（UTC），在此之前不会扣费。`,
            )
          : tr("Nothing is charged during the trial.", "试用期间不会扣费。"),
        hero: "trial-started-hero.png",
        paragraphs: [
          tr(
            `Your agents now run at full speed: no monthly Connect call cap${noSlowLane}.${credits > 0 ? ` ${credits.toLocaleString("en")} ${creditsName} are yours to use during the trial.` : ""}`,
            `你的 Agent 现在可以全速运行：不限每月 Connect 调用次数${noSlowLane}。${credits > 0 ? `试用期间另有 ${credits.toLocaleString("en")} ${creditsName} 可用。` : ""}`,
          ),
        ],
        sections: [
          // Everything the trial unlocks; its Credits are the trial's own, said above.
          ...(included.length
            ? [
                {
                  label: tr("Unlocked for your trial", "试用期间已解锁"),
                  type: "checklist" as const,
                  items: planPerkItems(
                    { ...content.perks!, plan: { ...content.perks!.plan, credits: 0 } },
                    tr,
                    "all",
                  ),
                },
              ]
            : []),
          {
            label: tr("What happens next", "接下来会怎样"),
            type: "timeline",
            stages: [
              {
                label: tr("Today", "今天"),
                value: tr("Trial started", "试用开始"),
                state: "current",
              },
              {
                label: trialEnd ?? tr("Trial ends", "试用结束"),
                value:
                  charge === null
                    ? tr("First charge", "首次扣费")
                    : tr(`First charge: ${charge}`, `首次扣费：${charge}`),
                state: "next",
              },
              {
                label: tr("Then", "之后"),
                value: yearly
                  ? tr("Renews every year", "每年自动续费")
                  : tr("Renews every month", "每月自动续费"),
                state: "next",
              },
            ],
          },
          {
            label: tr("Your trial", "试用详情"),
            type: "facts",
            rows: [
              { label: tr("Plan", "套餐"), value: name },
              ...(charge === null ? [] : [{ label: tr("Price", "价格"), value: charge }]),
              ...(trialEnd ? [{ label: tr("First charge", "首次扣费"), value: trialEnd }] : []),
            ],
          },
          {
            type: "paragraph",
            text: tr(
              `To keep ${name}, you do not need to do anything: the payment method you saved is charged when the trial ends. To stop before the first charge, choose Cancel renewal in Settings → Plan & usage before the trial ends. ${name} stays until then and you are not charged; computers and routines beyond the Free plan then pause, and nothing is deleted.`,
              `如果要继续使用 ${name}，无需任何操作：试用结束时会从你保存的付款方式扣款。如果不想被扣费，请在试用结束前到“设置 → 套餐与用量”选择“取消续费”：${name} 仍可用到试用结束，不会扣费；之后超出 Free 套餐的电脑和 routine 会暂停，不会删除任何内容。`,
            ),
          },
        ],
        cta: { href: content.links.billing, label: tr("View plan & usage", "查看套餐与用量") },
      };
    }
    case "free_allowance_near": {
      // Sent once a month, when a Free account has used 80% of its allowance.
      const trial = content.proTrial,
        reset = content.allowanceResetsAt ? date(content.allowanceResetsAt) : null,
        used =
          content.allowanceUsedCalls === undefined
            ? null
            : content.allowanceUsedCalls.toLocaleString("en-US");
      return {
        subject: tr(
          "You have used most of this month’s Free calls",
          "本月 Free 调用额度已用掉大部分",
        ),
        preheader: trial
          ? tr(
              `Try Pro free for ${trial.days} days before you run out.`,
              `额度用完之前，可以先免费试用 ${trial.days} 天 Pro。`,
            )
          : tr("Choose Pro before you run out.", "额度用完之前，可以升级 Pro。"),
        eyebrow: tr("80% of Free calls used", "Free 额度已用 80%"),
        headline:
          used && calls
            ? tr(`${used} of ${calls} Free calls used`, `本月已用 ${used} / ${calls} 次免费调用`)
            : tr("Most of this month’s Free calls are used", "本月免费调用已用掉大部分"),
        intro: reset
          ? tr(`Your allowance comes back on ${reset} (UTC).`, `你的额度将于 ${reset}（UTC）恢复。`)
          : tr("Your allowance comes back at the monthly reset.", "你的额度将在月度重置后恢复。"),
        hero: "trial-ending-hero.png",
        paragraphs: [
          content.slowLane
            ? tr(
                `When the rest is used, tools that only read keep working in the slow lane at ${perMinute} calls a minute, and calls that change files, run commands or act in an App pause until the reset.`,
                `剩余额度用完后，只读取的工具会以每分钟 ${perMinute} 次的慢速通道继续运行；修改文件、运行命令或在应用中操作的调用会暂停，直到月度重置。`,
              )
            : tr(
                "When the rest is used, your AI's Remote Arc calls pause until the reset: it cannot read or change files, run commands or act in an App.",
                "剩余额度用完后，AI 的 Remote Arc 调用会暂停到月度重置：无法读取或修改文件、运行命令，也不能在应用中操作。",
              ),
        ],
        sections: [
          {
            label: tr("With Pro", "升级 Pro 后"),
            type: "checklist",
            items: proAdds.length
              ? [...proAdds, tr("Cancel any time", "随时可以取消")]
              : [
                  tr("No call cap", "不限调用次数"),
                  ...(content.slowLane ? [tr("No slow lane", "没有慢速通道")] : []),
                  tr("Change files, run commands and use Apps", "可修改文件、运行命令和使用应用"),
                  tr("Cancel any time", "随时可以取消"),
                ],
          },
          {
            type: "paragraph",
            text: trial
              ? tr(
                  `Try Pro free for ${trial.days} days: save a payment method to start, nothing is charged during the trial, and you can cancel any time before it ends.`,
                  `Pro 可免费试用 ${trial.days} 天：绑定付款方式即可开始，试用期间不扣费，结束前可随时取消。`,
                )
              : proPrice
                ? tr(`Pro is ${proPrice}.`, `Pro 价格为 ${proPrice}。`)
                : tr("Pro has no call cap.", "Pro 不限调用次数。"),
          },
        ],
        cta: trial
          ? {
              href: content.links.checkout,
              label: tr(`Start ${trial.days}-day free trial`, `开始 ${trial.days} 天免费试用`),
            }
          : { href: content.links.checkout, label: tr("Choose Pro", "升级 Pro") },
      };
    }
    case "free_allowance_used": {
      // Sent once a month, when a Free account uses the last call of its allowance.
      // Past it, through November 2026, reads continue in the slow lane and calls that
      // change something pause; from December every call pauses until the reset.
      const trial = content.proTrial,
        reset = content.allowanceResetsAt ? date(content.allowanceResetsAt) : null;
      return {
        subject: tr("You have used this month’s Free calls", "本月 Free 调用额度已用完"),
        preheader: trial
          ? content.slowLane
            ? tr(
                `Start a ${trial.days}-day Pro trial to keep your agents at full speed.`,
                `开始 ${trial.days} 天 Pro 试用，让你的 Agent 继续全速运行。`,
              )
            : tr(
                `Start a ${trial.days}-day Pro trial to keep your agents working.`,
                `开始 ${trial.days} 天 Pro 试用，让你的 Agent 继续工作。`,
              )
          : content.slowLane
            ? tr(
                "Choose Pro to keep your agents at full speed.",
                "升级 Pro，让你的 Agent 继续全速运行。",
              )
            : tr("Choose Pro to keep your agents working.", "升级 Pro，让你的 Agent 继续工作。"),
        eyebrow: tr("Allowance used", "额度已用完"),
        headline: calls
          ? tr(`All ${calls} Free calls are used`, `本月 ${calls} 次免费调用已用完`)
          : tr("This month’s Free calls are used", "本月免费调用已用完"),
        intro: reset
          ? tr(`Your allowance comes back on ${reset} (UTC).`, `你的额度将于 ${reset}（UTC）恢复。`)
          : tr("Your allowance comes back at the monthly reset.", "你的额度将在月度重置后恢复。"),
        hero: "trial-ending-hero.png",
        paragraphs: [
          content.slowLane
            ? tr(
                `Until the reset, tools that only read keep working in the slow lane at ${perMinute} calls a minute. Calls that change files, run commands or act in an App pause.`,
                `在月度重置前，只读取的工具会以每分钟 ${perMinute} 次的慢速通道继续运行；修改文件、运行命令或在应用中操作的调用会暂停。`,
              )
            : tr(
                "Until the reset, your AI's Remote Arc calls are paused: it cannot read or change files, run commands or act in an App.",
                "在月度重置前，AI 的 Remote Arc 调用会暂停：无法读取或修改文件、运行命令，也不能在应用中操作。",
              ),
        ],
        sections: [
          {
            label: tr("Choose how to continue", "选择接下来的方式"),
            type: "compare",
            options: [
              {
                name: "Free",
                price: "US$0",
                items: content.slowLane
                  ? [
                      slowLane,
                      tr("Read-only tools until the reset", "重置前只能使用读取类工具"),
                      tr("Back to full speed at the monthly reset", "月度重置后恢复"),
                    ]
                  : [
                      tr("Calls paused until the reset", "重置前调用暂停"),
                      tr("Back at the monthly reset", "月度重置后恢复"),
                    ],
              },
              {
                name: "Pro",
                price: proPrice ?? tr("Full speed all month", "整月全速"),
                badge: trial
                  ? tr(`${trial.days}-day free trial`, `${trial.days} 天免费试用`)
                  : tr("Recommended", "推荐"),
                highlight: true,
                items: proAdds.length
                  ? [...proAdds, tr("Cancel any time", "随时可以取消")]
                  : [
                      tr("No call cap", "不限调用次数"),
                      ...(content.slowLane ? [tr("No slow lane", "没有慢速通道")] : []),
                      tr(
                        "Change files, run commands and use Apps",
                        "可修改文件、运行命令和使用应用",
                      ),
                      tr("Cancel any time", "随时可以取消"),
                    ],
              },
            ],
          },
          {
            type: "paragraph",
            text: trial
              ? tr(
                  `Try Pro free for ${trial.days} days: save a payment method to start, nothing is charged during the trial, and you can cancel any time before it ends.`,
                  `Pro 可免费试用 ${trial.days} 天：绑定付款方式即可开始，试用期间不扣费，结束前可随时取消。`,
                )
              : content.slowLane
                ? tr(
                    "Choose Pro to keep your agents at full speed, with no call cap and no slow lane.",
                    "选择 Pro，让你的 Agent 保持全速：不限调用次数，也没有慢速通道。",
                  )
                : tr(
                    "Choose Pro to keep your agents working, with no call cap.",
                    "选择 Pro，让你的 Agent 继续工作，不限调用次数。",
                  ),
          },
        ],
        cta: trial
          ? {
              href: content.links.checkout,
              label: tr(`Start ${trial.days}-day free trial`, `开始 ${trial.days} 天免费试用`),
            }
          : checkout,
      };
    }
    case "checkout_reminder": {
      // Sent once, a day after someone opened a plan checkout and did not finish it.
      // `plan` is the offer they chose; links.checkout reopens checkout with it selected.
      const plan = content.plan;
      if (!plan) throw Error("plan_details_required");
      const trial = content.proTrial,
        credits = plan.credits ?? 0,
        yearly = plan.interval === "year";
      return {
        subject: tr(
          `Your ${plan.label} checkout isn't finished`,
          `你的 ${plan.label} 订阅还没有完成`,
        ),
        preheader: trial
          ? tr(
              `Your ${trial.days}-day free trial of ${plan.label} is still available.`,
              `${plan.label} 的 ${trial.days} 天免费试用仍然可以开始。`,
            )
          : tr(
              `${plan.label} is one step away. Nothing has been charged.`,
              `只差一步就能开通 ${plan.label}，目前没有任何扣费。`,
            ),
        eyebrow: tr("Checkout not finished", "订阅未完成"),
        headline: tr(`Still thinking about ${plan.label}?`, `还在考虑 ${plan.label} 吗？`),
        intro: tr(
          "You opened checkout but didn't finish. Nothing has been charged.",
          "你打开了结账页面，但还没有完成，目前没有任何扣费。",
        ),
        hero: "trial-started-hero.png",
        paragraphs: [
          trial
            ? tr(
                `You can still try ${plan.label} free for ${trial.days} days: save a payment method to start, nothing is charged during the trial, and you can cancel any time before it ends.`,
                `${plan.label} 仍可免费试用 ${trial.days} 天：绑定付款方式即可开始，试用期间不扣费，结束前可随时取消。`,
              )
            : tr(
                `The button below opens checkout with ${plan.label} already selected, so finishing takes about a minute.`,
                `点击下方按钮会打开已选好 ${plan.label} 的结账页面，大约一分钟就能完成。`,
              ),
        ],
        sections: [
          {
            label: tr(`What ${plan.label} includes`, `${plan.label} 包含`),
            type: "checklist",
            items: included.length
              ? [...included, tr("Cancel any time", "随时可以取消")]
              : [
                  tr("No monthly Connect call cap", "不限每月 Connect 调用次数"),
                  ...(credits > 0
                    ? [
                        tr(
                          `${credits.toLocaleString("en")} ${creditsName} each month`,
                          `每月 ${credits.toLocaleString("en")} ${creditsName}`,
                        ),
                      ]
                    : []),
                  tr("Change files, run commands and use Apps", "可修改文件、运行命令和使用应用"),
                  tr("Cancel any time", "随时可以取消"),
                ],
          },
          {
            label: tr("Your choice", "你选择的套餐"),
            type: "facts",
            rows: [
              { label: tr("Plan", "套餐"), value: plan.label },
              {
                label: tr("Price", "价格"),
                value: yearly
                  ? tr(`${dollars(plan.cents)}/year`, `${dollars(plan.cents)}/年`)
                  : tr(`${dollars(plan.cents)}/month`, `${dollars(plan.cents)}/月`),
              },
            ],
          },
        ],
        cta: trial
          ? {
              href: content.links.checkout,
              label: tr(`Start ${trial.days}-day free trial`, `开始 ${trial.days} 天免费试用`),
            }
          : { href: content.links.checkout, label: tr("Finish checkout", "完成订阅") },
      };
    }
    case "trial_ended": {
      // Sent once, when a Pro or Max trial ends without a plan. `plan` is the plan
      // trialled, at today's price; links.checkout opens checkout on it.
      const plan = content.plan;
      if (!plan) throw Error("plan_details_required");
      const usage = content.trialUsage ?? { runs: 0, credits: "0" },
        tried = usage.runs > 0,
        credits = plan.credits ?? 0,
        yearly = plan.interval === "year";
      return {
        subject: tr(`Your ${plan.label} trial has ended`, `你的 ${plan.label} 试用已结束`),
        preheader: tr(
          `You are back on Free. Choose ${plan.label} to pick up where you left off.`,
          `你的账号已回到 Free，开通 ${plan.label} 即可继续。`,
        ),
        eyebrow: tr("Trial ended", "试用已结束"),
        headline: tried
          ? tr(`Thanks for trying ${plan.label}`, `感谢试用 ${plan.label}`)
          : tr(`Your ${plan.label} trial has ended`, `你的 ${plan.label} 试用已结束`),
        intro: tr(
          "Your account is back on Free. Nothing has been charged.",
          "你的账号已回到 Free，没有产生任何扣费。",
        ),
        hero: "trial-ending-hero.png",
        paragraphs: [
          tried
            ? tr(
                `During the trial, Arc ran ${usage.runs} ${usage.runs === 1 ? "task" : "tasks"} for you and used ${usage.credits} ${creditsName}.`,
                `试用期间，Arc 为你运行了 ${usage.runs} 个任务，使用了 ${usage.credits} ${creditsName}。`,
              )
            : tr(
                `It looks like you did not get to run Arc during the trial. With ${plan.label}, your agents have no call cap and you get ${creditsName} every month to hand work to Arc.`,
                `看起来试用期间你还没来得及使用 Arc。开通 ${plan.label} 后，Agent 不受调用次数限制，每月还有 ${creditsName} 可以把工作交给 Arc。`,
              ),
          ...(calls
            ? [
                tr(
                  `Free still includes ${calls} calls a month.`,
                  `Free 每月仍包含 ${calls} 次调用。`,
                ),
              ]
            : []),
        ],
        sections: [
          {
            label: tr(`What ${plan.label} includes`, `${plan.label} 包含`),
            type: "checklist",
            items: included.length
              ? [...included, tr("Cancel any time", "随时可以取消")]
              : [
                  tr("No monthly Connect call cap", "不限每月 Connect 调用次数"),
                  ...(credits > 0
                    ? [
                        tr(
                          `${credits.toLocaleString("en")} ${creditsName} each month`,
                          `每月 ${credits.toLocaleString("en")} ${creditsName}`,
                        ),
                      ]
                    : []),
                  tr("Cancel any time", "随时可以取消"),
                ],
          },
          {
            label: tr("The plan you tried", "你试用的套餐"),
            type: "facts",
            rows: [
              { label: tr("Plan", "套餐"), value: plan.label },
              {
                label: tr("Price", "价格"),
                value: yearly
                  ? tr(`${dollars(plan.cents)}/year`, `${dollars(plan.cents)}/年`)
                  : tr(`${dollars(plan.cents)}/month`, `${dollars(plan.cents)}/月`),
              },
            ],
          },
        ],
        cta: {
          href: content.links.checkout,
          label: tr(`Choose ${plan.label}`, `开通 ${plan.label}`),
        },
      };
    }
    case "payment_failed": {
      // A transactional notice: a subscription payment was declined. Stripe retries
      // it, and a payment method saved in Settings is used for the next attempt.
      const payment = content.payment;
      if (!payment) throw Error("payment_details_required");
      const amount = dollars(payment.amountCents),
        days = payment.graceDays === 1 ? "1 day" : `${payment.graceDays} days`;
      return {
        subject: tr("Your Remote Arc payment didn't go through", "你的 Remote Arc 付款未成功"),
        preheader: tr(
          "Update your payment method to keep your plan.",
          "更新付款方式，即可保留你的套餐。",
        ),
        eyebrow: tr("Payment failed", "付款失败"),
        headline: tr("We couldn't take your payment", "这次扣款没有成功"),
        intro: tr(
          `Your plan stays active for about ${days} while we try again.`,
          `重试期间，你的套餐会继续保留约 ${payment.graceDays} 天。`,
        ),
        // Time running out, not the plan-started artwork with its success check.
        hero: "trial-ending-hero.png",
        paragraphs: [
          tr(
            `A payment of ${amount} for your Remote Arc subscription was declined. Update your payment method in Settings → Plan & usage, and the next automatic attempt will use it.`,
            `你的 Remote Arc 订阅有一笔 ${amount} 的扣款被拒绝。请在“设置 → 套餐与用量”中更新付款方式，下一次自动扣款会使用新的付款方式。`,
          ),
        ],
        sections: [
          {
            label: tr("Payment", "付款"),
            type: "facts",
            rows: [
              { label: tr("Amount due", "应付金额"), value: amount },
              {
                label: tr("Plan stays active for", "套餐保留"),
                value: tr(`About ${days}`, `约 ${payment.graceDays} 天`),
              },
            ],
          },
          {
            type: "paragraph",
            text: tr(
              "If the payment still fails after that, your account moves to Free.",
              "如果之后扣款仍然失败，你的账号会转为 Free。",
            ),
          },
        ],
        cta: { href: content.links.billing, label: tr("Update payment method", "更新付款方式") },
      };
    }
    case "plan_started": {
      const plan = content.plan;
      if (!plan) throw Error("plan_details_required");
      // No call cap: as published when the catalog was read, else Pro's own terms.
      const unlimited = content.perks
          ? content.perks.plan.callCap === null
          : plan.id === PLAN_IDS.pro,
        credits = plan.credits ?? 0,
        yearly = plan.interval === "year",
        monthlyCredits = tr(
          `${credits.toLocaleString("en")} ${creditsName} are ready for each month you have paid for.`,
          `每个已付费月份都有 ${credits.toLocaleString("en")} ${creditsName} 可用。`,
        );
      return {
        subject: tr(`Your ${plan.label} plan is active`, `你的 ${plan.label} 套餐已开通`),
        preheader: tr(`Thanks for choosing ${plan.label}.`, `感谢选择 ${plan.label}。`),
        eyebrow: tr("Plan confirmed", "套餐已开通"),
        headline: tr(`Thanks, ${plan.label} is active`, `感谢订阅，${plan.label} 已开通`),
        intro: tr("Everything below is ready to use right now.", "下面这些现在就可以使用。"),
        hero: "plan-started-hero.png",
        paragraphs: [
          unlimited
            ? tr(
                `Your agents now run at full speed: no monthly call cap${noSlowLane}.`,
                `你的 Agent 现在可以全速运行：不限每月调用次数${noSlowLane}。`,
              ) + (credits > 0 ? tr(" ", "") + monthlyCredits : "")
            : tr(
                `Your monthly ${creditsName} are ready for Arc, along with unlimited Connect calls.`,
                `本月 ${creditsName} 已可用于 Arc，Connect 调用也不限次数。`,
              ),
        ],
        sections: [
          {
            // Everything the plan includes; numbers it raises over the plan below
            // (Free for Pro, Pro for Max) show what that was, so what is new stands out.
            label: included.length
              ? tr(`What ${plan.label} unlocks`, `${plan.label} 已为你解锁`)
              : tr("Included now", "现在可以使用"),
            type: "checklist",
            items: included.length
              ? included
              : unlimited
                ? [
                    tr("No monthly Connect call cap", "不限每月 Connect 调用次数"),
                    ...(content.slowLane
                      ? [
                          tr(
                            "No slow lane: agents run at full speed",
                            "没有慢速通道，Agent 全速运行",
                          ),
                        ]
                      : []),
                    ...(credits > 0
                      ? [
                          tr(
                            `${credits.toLocaleString("en")} ${creditsName} each month`,
                            `每月 ${credits.toLocaleString("en")} ${creditsName}`,
                          ),
                        ]
                      : []),
                  ]
                : [
                    tr(`Monthly ${creditsName} for Arc`, `每月 ${creditsName}，可用于 Arc`),
                    tr("Unlimited Connect calls", "不限次数的 Connect 调用"),
                  ],
          },
          {
            label: plan.prepaid ? tr("Your plan", "套餐详情") : tr("Your subscription", "订阅详情"),
            type: "facts",
            rows: [
              { label: tr("Plan", "套餐"), value: plan.label },
              {
                label: tr("Price", "价格"),
                value: plan.prepaid
                  ? yearly
                    ? tr(`${dollars(plan.cents)} for 1 year`, `${dollars(plan.cents)}，1 年`)
                    : tr(`${dollars(plan.cents)} for 1 month`, `${dollars(plan.cents)}，1 个月`)
                  : yearly
                    ? tr(`${dollars(plan.cents)}/year`, `${dollars(plan.cents)}/年`)
                    : tr(`${dollars(plan.cents)}/month`, `${dollars(plan.cents)}/月`),
              },
              ...(plan.periodEnd
                ? [
                    {
                      label: plan.prepaid ? tr("Ends on", "到期日期") : tr("Renews on", "续费日期"),
                      value: date(plan.periodEnd),
                    },
                  ]
                : []),
            ],
          },
          {
            type: "paragraph",
            text: plan.prepaid
              ? tr(
                  "This plan was paid once and does not renew. To keep it after it ends, buy another period in Settings → Plan & usage. Stripe sends your payment receipt separately.",
                  "此套餐为一次性付款，不会自动续费。到期后如需继续使用，请在“设置 → 套餐与用量”中再购买一期。Stripe 会另外发送付款收据。",
                )
              : tr(
                  "You can review usage, change or cancel your plan at any time in Settings → Plan & usage. Stripe sends your payment receipt separately.",
                  "你可以随时在“设置 → 套餐与用量”中查看用量、变更或取消套餐。Stripe 会另外发送付款收据。",
                ),
          },
        ],
        cta: { href: content.links.billing, label: tr("View plan & usage", "查看套餐与用量") },
      };
    }
  }
}

function sectionHtml(section: Section) {
  const label = section.label ? emailLabel(section.label) : "";
  switch (section.type) {
    case "paragraph":
      return label + emailParagraph(escapeHtml(section.text));
    case "facts":
      return label + emailFacts(section.rows);
    case "cards":
      return label + emailSteps(section.cards, EMAIL_MARK);
    case "timeline":
      return label + emailTimeline(section.stages, EMAIL_MARK);
    case "compare":
      return label + emailCompare(section.options, EMAIL_MARK);
    case "checklist":
      return label + emailChecklist(section.items, EMAIL_MARK);
  }
}

function sectionText(section: Section) {
  const lines = (() => {
    switch (section.type) {
      case "paragraph":
        return [section.text];
      case "facts":
        return section.rows.map((row) => `${row.label}: ${row.value}`);
      case "cards":
        return emailStepsText(section.cards);
      case "timeline":
        return section.stages.map((stage) => `- ${stage.label}: ${stage.value}`);
      case "compare":
        return section.options.flatMap((option) => [
          `${option.name} (${option.price})`,
          ...option.items.map((item) => `- ${item}`),
        ]);
      case "checklist":
        return section.items.map((item) => `- ${item}`);
    }
  })();
  return [...(section.label ? [section.label] : []), ...lines].join("\n");
}

export function lifecycleEmail(content: LifecycleContent) {
  const zh = content.locale === "zh",
    tr = (en: string, cn: string) => (zh ? cn : en);
  const c = copy(content);
  const unsubscribe = content.links.unsubscribe;
  const body =
    c.paragraphs.map((text) => emailParagraph(escapeHtml(text))).join("") +
    c.sections.map(sectionHtml).join("");
  const footer =
    (unsubscribe
      ? tr(
          "You are receiving this because you have a Remote Arc account.",
          "你收到这封邮件，是因为你注册了 Remote Arc 账号。",
        )
      : content.kind === "payment_failed"
        ? tr(
            "This is a billing notice for your Remote Arc account.",
            "这是关于你 Remote Arc 账号付款的通知。",
          )
        : tr(
            "This is a confirmation for your Remote Arc account.",
            "这是你的 Remote Arc 账号确认邮件。",
          )) +
    "<br>" +
    (unsubscribe
      ? `<a href="${escapeHtml(unsubscribe)}" style="color:#71717a;text-decoration:underline">${tr("Unsubscribe", "退订")}</a> &nbsp;·&nbsp; `
      : "") +
    `<a href="https://remotearc.app${zh ? "/zh" : ""}/privacy" style="color:#71717a;text-decoration:underline">${tr("Privacy", "隐私政策")}</a>`;
  const signoff = tr("Questions? Just reply to this email.", "有任何问题，直接回复这封邮件即可。");
  const team = tr("The Remote Arc team", "Remote Arc 团队");
  const html = renderEmailShell({
    lang: zh ? "zh-CN" : "en",
    subject: c.subject,
    preheader: c.preheader,
    accent: EMAIL_ACCENT,
    layout: "spotlight",
    eyebrow: c.eyebrow,
    headline: c.headline,
    intro: c.intro,
    hero: { src: art(c.hero), width: 552, height: 276, alt: "" },
    body,
    cta: c.cta,
    signoff: `${escapeHtml(signoff)}<br><strong style="color:#1d1d21;font-weight:600">${escapeHtml(team)}</strong>`,
    footer,
  });
  const text = [
    c.headline,
    c.intro,
    ...c.paragraphs,
    ...c.sections.map(sectionText),
    `${c.cta.label}: ${c.cta.href}`,
    `${signoff}\n${team}`,
    ...(unsubscribe ? [`${tr("Unsubscribe", "退订")}: ${unsubscribe}`] : []),
  ].join("\n\n");
  return { subject: c.subject, html, text };
}
