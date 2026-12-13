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
/**
 * An Agent with runner_state_v1 sends this when what the Dashboard lists about
 * its browser tasks changes. It carries no task details: open Dashboards reload.
 */
export type RunnerChangedMessage = { type: "runner_changed" };
/** What an Agent tells the Relay about its browser tasks unasked. */
export type RunnerAgentNotice = RunnerAttentionMessage | RunnerChangedMessage;
export type RunnerAttentionAck = {
  type: "runner_attention_ack";
  event_id: string;
  kind: RunnerAttentionMessage["kind"];
};
export type RunnerFrameMessage = { type: "runner_frame"; session_id: string; data: string };
