/** Browser Runner live view and attention messages between the Relay and the Agent. */

/** Internal Dashboard control; not part of the AI tool surface. */
export type RunnerViewControl = {
  type: "runner_view";
  session_id: string;
  action: "watch" | "stop";
  jpeg?: boolean;
};
export type RunnerVideoSignal = {
  type: "runner_video";
  session_id: string;
  stream_id: string;
  action: "start" | "stop" | "offer" | "answer" | "ready" | "ended";
  sdp?: string;
  mid?: string;
};
export type RunnerAttentionMessage = {
  type: "runner_attention";
  event_id: string;
  session_id: string;
  task_id: string;
  kind: "captcha" | "sign_in" | "otp" | "scope" | "reminder" | "resolved";
  origin: string;
  title?: string;
};
export type RunnerAttentionAck = {
  type: "runner_attention_ack";
  event_id: string;
  kind: RunnerAttentionMessage["kind"];
};
export type RunnerFrameMessage = { type: "runner_frame"; session_id: string; data: string };
