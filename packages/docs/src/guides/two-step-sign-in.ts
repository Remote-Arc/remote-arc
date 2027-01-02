import type { DocTopic } from "../catalog.js";

/**
 * How to turn two-step sign-in on, use it, move it to another phone and get back in.
 * Buttons are named as Settings names them; the pages that ask for the second step are
 * in English only, so the Chinese keeps their words.
 */
export const twoStepSignInTopic: DocTopic = {
  slug: "two-step-sign-in",
  group: "understand",
  title: { en: "Two-step sign-in", zh: "两步登录" },
  description: {
    en: "Protect your account with an authenticator app, or with your fingerprint, face or a security key, and get back in when you lose your phone.",
    zh: "用验证器 App，或者指纹、面容、安全密钥保护你的账号，以及手机丢了怎样重新登录。",
  },
  sections: [
    {
      heading: { en: "What it does", zh: "它有什么用" },
      text: {
        en: "After Google, Apple or a code we email you, signing in asks for one thing more: something you have with you. Someone who gets into your email can't just sign in to RemoteArc.",
        zh: "用 Google、Apple 或邮箱验证码登录后，还要再验证一样你带在身边的东西。别人即使进了你的邮箱，也不能直接登录 RemoteArc。",
      },
      list: {
        items: [
          {
            en: "Authenticator app: 6-digit codes from an app on your phone, such as Google Authenticator or 1Password.",
            zh: "验证器 App：手机上的 App 生成的 6 位验证码，例如 Google Authenticator 或 1Password。",
          },
          {
            en: "Fingerprint, face or key: what unlocks your device, or a security key. It's the safest way, because it works only on RemoteArc's own pages.",
            zh: "指纹、面容或安全密钥：你平时解锁设备的方式，或者一把安全密钥。这是最安全的方式，因为它只在 RemoteArc 自己的网页上有效。",
          },
        ],
      },
      paragraphs: [
        {
          en: "Either one is enough, and you can have both. It stays off until you turn it on. Computers, apps and AIs that are already signed in stay signed in.",
          zh: "有一样就够，两样都加也可以。你不打开，它就一直关着。已经登录的电脑、应用和 AI 不受影响。",
        },
      ],
    },
    {
      heading: { en: "Turn it on with an app", zh: "用验证器 App 打开" },
      text: {
        en: "In the Dashboard, open **Settings**, **Security** and look under **How you sign in**.",
        zh: "在 Dashboard 打开“设置”的“安全”，找到“怎么登录”。",
      },
      list: {
        ordered: true,
        items: [
          {
            en: "Next to **Authenticator app**, choose **Add**. If it's a while since you signed in, you're asked to sign in again first.",
            zh: "在“验证器 App”旁边选“添加”。如果离上次登录已经有一会儿，会先请你重新登录。",
          },
          {
            en: "Scan the code with the app on your phone, and choose **Continue**. If you're on that phone now, choose **Open my app** first.",
            zh: "用手机上的验证器 App 扫码，再选“继续”。如果你正在用这部手机操作，先选“打开验证器 App”。",
          },
          {
            en: "Type the 6 digits the app shows for RemoteArc, and choose **Turn on**.",
            zh: "输入 App 里 RemoteArc 的 6 位数字，再选“开启”。",
          },
          {
            en: "Save the 10 recovery codes somewhere other than your phone. They're shown only then.",
            zh: "把 10 个恢复码存在手机以外的地方。它们只在这时显示。",
          },
        ],
      },
      note: {
        en: "Each recovery code signs you in once when you don't have your phone. Without your phone and without a code, getting back in takes three days.",
        zh: "手机不在身边时，每个恢复码可以登录一次。手机和恢复码都没有时，要等三天才能重新登录。",
      },
    },
    {
      heading: {
        en: "Turn it on with a fingerprint, face or key",
        zh: "用指纹、面容或安全密钥打开",
      },
      text: {
        en: "In the same place, choose **Add** next to **Fingerprint, face or key** and follow your browser. This is also called a passkey.",
        zh: "在同一个地方，选“指纹、面容或安全密钥”旁边的“添加”，再按浏览器的提示做。它也叫通行密钥（Passkey）。",
      },
      paragraphs: [
        {
          en: "Add one on each device or password manager you sign in with. Any of them works.",
          zh: "每台登录用的设备或密码管理器都可以加一个，用任意一个都行。",
        },
      ],
    },
    {
      heading: { en: "Get a new phone", zh: "换新手机" },
      text: {
        en: "Do this while you still have the old one. It works until the new one is set up.",
        zh: "趁旧手机还在时做。新手机设置好之前，旧的照常能用。",
      },
      list: {
        ordered: true,
        items: [
          {
            en: "In **Settings**, **Security**, choose **Manage** next to **Authenticator app**. Next to **Move to a new phone**, choose **Move**.",
            zh: "在“设置”的“安全”里，选“验证器 App”旁边的“管理”，再选“换到新手机”旁边的“更换”。",
          },
          {
            en: "Confirm that it's you: with your fingerprint, face or key if you added one, or else with a code from the old phone. A recovery code works too.",
            zh: "确认是你本人：加过指纹、面容或安全密钥就用它，没有就用旧手机上的验证码。用一个恢复码也可以。",
          },
          {
            en: "Scan the new code with the new phone and type the 6 digits it shows.",
            zh: "用新手机扫新的码，再输入它显示的 6 位数字。",
          },
        ],
      },
    },
    {
      heading: { en: "If you lose your phone", zh: "手机丢了" },
      text: {
        en: "Sign in with a recovery code, then set up your new phone.",
        zh: "先用恢复码登录，再设置新手机。",
      },
      list: {
        ordered: true,
        items: [
          {
            en: "Sign in as usual. When you're asked for the 6-digit code, choose **Try another way** and enter one of your recovery codes.",
            zh: "照常登录。要你输入 6 位验证码时，选“Try another way”，输入一个恢复码。这几个页面只有英文。",
          },
          {
            en: "In **Settings**, **Security**, move the authenticator app to your new phone, as above. Another recovery code confirms that it's you.",
            zh: "在“设置”的“安全”里，按上面的步骤把验证器 App 换到新手机。这时要再用一个恢复码确认是你本人。",
          },
          {
            en: "Next to **Recovery codes**, choose **New codes** and save them. The old ones stop working.",
            zh: "在“恢复码”旁边选“生成新的”，把新的存好。旧的全部作废。",
          },
        ],
      },
    },
    {
      heading: { en: "If you lost the recovery codes too", zh: "恢复码也没有了" },
      text: {
        en: "You can have two-step sign-in turned off. It takes three days, so that nobody can do it without you knowing.",
        zh: "可以申请关闭两步登录。要等三天，这样别人没法在你不知道的时候关掉它。",
      },
      list: {
        ordered: true,
        items: [
          {
            en: "Sign in as usual. When you're asked for the second step, choose **See how to get back in**. If you don't see it, choose **Try another way** first.",
            zh: "照常登录。要你再验证一步时，选“See how to get back in”。没看到的话，先选“Try another way”。这几个页面也只有英文。",
          },
          {
            en: "Choose **Ask to turn it off**. We email you at once, and again a day before you can use it. Devices where you're signed in show it too.",
            zh: "选“Ask to turn it off”。我们会马上给你发一封邮件，能用的前一天再发一封。已登录的设备上也会显示。",
          },
          {
            en: "After the three days, sign in again and choose **Turn off and sign in**. You have 7 days to do it.",
            zh: "三天以后再登录一次，选“Turn off and sign in”。你有 7 天时间。",
          },
          {
            en: "Set up two-step sign-in again in **Settings**, **Security**, with your new phone.",
            zh: "在“设置”的“安全”里，用新手机重新打开两步登录。",
          },
        ],
      },
      note: {
        en: "Did someone else ask for it? Cancel the request with the link in our email, or on any device where you're signed in, and change the password of your email account.",
        zh: "不是你申请的？用我们邮件里的链接，或者在任何一台已登录的设备上取消申请，再修改你邮箱的密码。",
      },
    },
    {
      heading: { en: "If a code isn't accepted", zh: "验证码不对" },
      text: {
        en: "Each code works once and changes every 30 seconds. Wait for the next one and try again.",
        zh: "每个验证码只能用一次，每 30 秒换一个。等下一个出现后再试。",
      },
      list: {
        items: [
          {
            en: "Check that your phone sets its time automatically. With the wrong time, its codes are wrong too.",
            zh: "看看手机的时间是不是自动设置的。时间不对，验证码也会不对。",
          },
          {
            en: "After too many wrong codes, use a recovery code, or try again later.",
            zh: "输错太多次后，请用一个恢复码，或者过一阵再试。",
          },
        ],
      },
    },
    {
      heading: { en: "Turn it off", zh: "关闭" },
      text: {
        en: "In **Settings**, **Security**, choose **Manage** next to what you added, and turn it off or remove it there. You're asked to confirm that it's you.",
        zh: "在“设置”的“安全”里，选你添加的那一项旁边的“管理”，在那里关闭或移除。会先请你确认是你本人。",
      },
      paragraphs: [
        {
          en: "When none is left, signing in has no second step again and your recovery codes stop working.",
          zh: "一样都不剩时，登录就不再多验证一步，恢复码也会作废。",
        },
      ],
    },
  ],
  links: [
    ["/docs/security", "Security and data handling", "安全与数据处理"],
    ["/security-model", "Security model", "安全模型"],
    ["/docs/troubleshooting", "Troubleshooting", "排查问题"],
  ],
};
