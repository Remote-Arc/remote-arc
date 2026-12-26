/**
 * The first thing we have a person say to their AI, once it is connected. The AI looks up
 * the answer each time, so the words need no change when the product does. The Dashboard
 * and the website keep the same sentence as `connections.firstAsk.computers`.
 */
export const FIRST_ASK = {
  en: "Look at my computers, then tell me what RemoteArc can do for me and what's new.",
  zh: "看看我的电脑，告诉我 RemoteArc 能帮我做什么，最近有什么新功能。",
} as const;
