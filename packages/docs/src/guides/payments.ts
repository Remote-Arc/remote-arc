import type { DocCopy, DocSection } from "../catalog.js";

const copy = (en: string, zh: string): DocCopy => ({ en, zh });

/** /docs/payments: what a page about money says when it does not go through, and what to do. */
export const paymentsSections: DocSection[] = [
  {
    heading: copy("Your free trial did not start", "免费试用没有开成"),
    text: copy(
      "Nothing was charged. The page says which of these it was.",
      "没有扣款。页面会说明是下面哪一种。",
    ),
    list: {
      items: [
        copy(
          "**Your bank could not confirm the security code.** Check the 3 digits on the back of the card (American Express: 4 on the front), then press Start free trial again.",
          "**银行无法确认安全码。**核对卡背面的 3 位数字（美国运通卡是正面的 4 位），再点一次“开始免费试用”。",
        ),
        copy(
          "**This card was already used for a free trial.** Use another card, or subscribe without a trial.",
          "**这张卡已经用过免费试用。**换一张卡，或者不试用，直接订阅。",
        ),
        copy(
          "**This card can’t be used for a free trial.** Some cards only work for a normal payment. Use another card, or subscribe without a trial.",
          "**这张卡不能用来开通免费试用。**有些卡只能正常付款。换一张卡，或者不试用，直接订阅。",
        ),
        copy(
          "There is one trial for each account, and none for an account that has paid for a plan before.",
          "每个账号只能试用一次。付费订阅过的账号不能再试用。",
        ),
      ],
    },
  },
  {
    heading: copy("Your card was declined", "卡被拒了"),
    text: copy(
      "Your bank decides this, and nothing was charged. Try another card, or ask your bank to allow the payment and try again.",
      "这是银行决定的，没有扣款。换一张卡，或者请银行允许这笔付款，再试一次。",
    ),
    paragraphs: [
      copy(
        "Some banks open a window of their own to confirm a payment. Confirm it there and leave the page with the payment open until it says that it is done.",
        "有些银行会打开自己的窗口来确认付款。在那里确认，付款的页面不要关，等它说完成。",
      ),
    ],
  },
  {
    heading: copy(
      "A renewal or the first charge after a trial failed",
      "续费或试用后的第一次扣款没有成功",
    ),
    text: copy(
      "Overview says so in its first row, with the amount and what became of your plan. Press **Fix payment**.",
      "“概览”的第一行会写明，包括金额和你的套餐现在怎样。点“处理付款”。",
    ),
    list: {
      items: [
        copy(
          "Pay with another card: it is charged as soon as you save it. The button shows how much.",
          "换一张卡付款：保存这张卡时就会扣款，按钮上写着多少钱。",
        ),
        copy(
          "Or try the saved card once more. Your plan comes back as soon as the payment has gone through.",
          "或者用原来的卡再试一次。付款成功，套餐马上恢复。",
        ),
        copy(
          "If you do not want the plan any more, press **Cancel plan**. Nothing is charged.",
          "不想要这个套餐了，点“取消套餐”，不会扣款。",
        ),
      ],
    },
    note: copy(
      "Your computers, connections and settings stay on Free too. What is over the limits of Free waits until you pay.",
      "在 Free 上，你的电脑、连接和设置都还在。超过 Free 上限的部分会停着，付款以后恢复。",
    ),
  },
  {
    heading: copy("See what you have paid", "查看付过的钱"),
    text: copy(
      "**Settings**, **Billing** lists your invoices and shows your payment method. A receipt for each payment also comes by email.",
      "“设置”的“套餐与账单”里有账单记录和付款方式。每次付款，还会有一封收据邮件。",
    ),
  },
  {
    heading: copy("Change or stop your plan", "换套餐或停止续费"),
    text: copy("Both are in **Settings**, **Billing**.", "都在“设置”的“套餐与账单”里。"),
    list: {
      items: [
        copy(
          "A bigger plan starts at once, and you pay only the difference for the rest of the period.",
          "换更大的套餐马上生效，只付这个周期剩下部分的差价。",
        ),
        copy(
          "A smaller plan, or monthly instead of yearly, starts when the current period ends.",
          "换更小的套餐，或从年付改成月付，在当前周期结束时生效。",
        ),
        copy(
          "**Cancel renewal** keeps what you have paid for until the period ends, and charges nothing after that. In a trial, cancel before it ends: no reminder is sent.",
          "“取消续费”以后，已经付过的可以用到周期结束，之后不再扣款。试用要在结束前取消，我们不会发提醒。",
        ),
      ],
    },
    paragraphs: [
      copy(
        "What a plan includes, and what happens when your Arc usage runs out, is in [Usage and costs](/docs/usage-and-costs).",
        "套餐包含什么，Arc 用量用完了会怎样，见[用量与费用](/docs/usage-and-costs)。",
      ),
    ],
  },
  {
    heading: copy("A charge you do not know, or a refund", "不认识的扣款，或者想退款"),
    text: copy(
      "[Write to us](/support) from the email address of your account and say which payment it is. Never send card details.",
      "用你账号的邮箱[写信给我们](/support)，说明是哪一笔付款。不要发送卡片信息。",
    ),
  },
];
