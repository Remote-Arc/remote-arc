/**
 * The questions a signed-in visitor answers on the feedback page to apply for a
 * feedback reward. The website holds their wording; follow-up emails name how
 * many there are.
 */
export const FEEDBACK_INTERVIEW_QUESTIONS = ["task", "without", "friction", "wish", "pay"] as const;
export type FeedbackInterviewQuestion = (typeof FEEDBACK_INTERVIEW_QUESTIONS)[number];
