/** Live Desktop messages between the Dashboard, the Relay and the Agent (docs/live-computer.md). */

/** Relay to Agent: the 30-second capture lease, or the viewer's display
 * (-1 follows the pointer) and quality choice. A Relay that paces numbered
 * frames says with each watch whether every viewer draws changed regions
 * (patches) and whether one needs a whole frame next (key); an Agent that
 * does not know them ignores both. */
export type DesktopViewControl =
  | {
      type: "desktop_view";
      action: "watch";
      patches?: boolean;
      key?: boolean;
      /** To an Agent that offers video: every viewer plays it, so no JPEG. */
      video_only?: boolean;
    }
  | { type: "desktop_view"; action: "stop" }
  | { type: "desktop_view"; action: "options"; display: number; quality: DesktopViewQuality };
/** Viewer to Relay: this viewer draws changed regions (patches), and needs a
 * whole frame (key) because it has none or missed the one a frame names. */
export type DesktopViewerFramesMessage = { type: "frames"; patches?: boolean; key?: boolean };
export type DesktopViewQuality = "normal" | "low";
/** A pointer position as fractions (0 to 1) of the frame's display. */
export type DesktopPointer = { x: number; y: number };
/** Who holds the one system pointer: Remote Arc's AI or the person. */
export type DesktopCursorState = {
  ai?: DesktopPointer & { action?: string; seq?: number; acting?: boolean };
  user?: DesktopPointer;
  ai_active: boolean;
  user_active: boolean;
  /** The owner paused the AI from Live Desktop. */
  ai_paused?: boolean;
};
/** A changed region in frame pixels: a base64 JPEG drawn at x, y over the
 * frame the message names, with protected windows already masked. */
export type DesktopFramePatch = { x: number; y: number; w: number; h: number; data: string };
export type DesktopFrameMessage = {
  type: "desktop_frame";
  state: "live" | "locked" | "unsupported" | "error";
  /** Base64 JPEG with protected windows masked: a whole frame. */
  data?: string;
  /** Instead of data: the regions that changed since frame base. */
  patches?: DesktopFramePatch[];
  /** The frame's number, from an Agent whose Relay paces numbered frames. */
  seq?: number;
  /** With patches: the frame they are drawn over. */
  base?: number;
  width?: number;
  height?: number;
  display?: { index: number; count: number };
  masked_windows?: number;
  cursor?: DesktopCursorState | null;
  /** The picture is in the video: this frame carries only its details. */
  video?: true;
};
export type DesktopCursorMessage = { type: "desktop_cursor"; cursor: DesktopCursorState };

/** One input event from the owner's viewer. Points are fractions (0 to 1) of
 * the display the viewer saw. */
export type DesktopInputEvent =
  | {
      kind: "move" | "down" | "up" | "click" | "scroll";
      x: number;
      y: number;
      display: number;
      button?: "left" | "right" | "middle";
      /** A click's count: 2 for a double click. */
      count?: 1 | 2;
      /** Scroll notches, -10 to 10. */
      dx?: number;
      dy?: number;
    }
  | { kind: "key"; key: string; down: boolean }
  | { kind: "text"; text: string };

/** Relay to Agent: one viewer's input, in its session's sequence order, or
 * the end of its session (every key and button it held is released). */
export type DesktopInputMessage =
  | { type: "desktop_input"; session: string; seq: number; event: DesktopInputEvent }
  | { type: "desktop_input"; session: string; end: true };

/** Relay to Agent: the owner pauses or resumes the AI, or asks for the state. */
export type DesktopAIControl = { type: "desktop_ai"; action: "pause" | "resume" | "state" };

/** Agent to Relay to viewers: whether the AI is paused. */
export type DesktopControlStateMessage = {
  type: "desktop_control_state";
  ai_paused: boolean;
  reason: "current" | "paused" | "resumed";
};

/** Agent to Relay to the one viewer whose input was not sent, and why. */
export type DesktopInputRefusedMessage = {
  type: "desktop_input_refused";
  session?: string;
  error: string;
};

/** Relay to a viewer when it joins, and when the owner changes the switch:
 * whether it may use the mouse and keyboard, and pause or resume the AI. */
export type LiveHelloMessage = {
  type: "live_hello";
  control: boolean;
  ai_control: boolean;
  /** This viewer may play the picture as video (video_start). */
  video?: boolean;
};

/** Live Desktop video signaling (docs/live-computer.md). The Relay brokers
 * one H.264 publication per computer through the Realtime SFU; video never
 * crosses the Relay socket. Relay to Agent: start, answer, stop. Agent to
 * Relay: offer, ready, ended. Relay to viewer: offer, connected, fallback. */
export type DesktopVideoSignal = {
  type: "desktop_video";
  action: "start" | "answer" | "stop" | "offer" | "ready" | "ended" | "connected" | "fallback";
  stream_id?: string;
  sdp?: string;
  mid?: string;
};
/** Viewer to Relay: start, answer, playing or stop a video subscription. */
export type DesktopViewerVideoMessage =
  | { type: "video_start" }
  | { type: "video_answer"; stream_id: string; sdp: string }
  | { type: "video_playing"; stream_id: string }
  | { type: "video_stop" };

/** The kinds of AI that use a computer's desktop: a person's AI client in a
 * conversation, Arc, a routine or an Agent Orchestration agent. */
export const DESKTOP_CALLER_KINDS = ["conversation", "arc", "routine", "agent"] as const;
export type DesktopCallerKind = (typeof DESKTOP_CALLER_KINDS)[number];

/** Relay to viewer: which kind of AI uses the desktop now (one at a time),
 * when it changes and when a viewer opens. Never names the task or client. */
export type DesktopAICallerMessage = { type: "desktop_ai_caller"; kind: DesktopCallerKind };

/** Everything Live Desktop sends from the Relay to an Agent. */
export type DesktopRelayMessage =
  DesktopViewControl | DesktopInputMessage | DesktopAIControl | DesktopVideoSignal;

/** Everything Live Desktop sends from an Agent to the Relay. */
export type DesktopAgentMessage =
  | DesktopFrameMessage
  | DesktopCursorMessage
  | DesktopControlStateMessage
  | DesktopInputRefusedMessage
  | DesktopVideoSignal;

/** Why a computer offers no desktop control, and so no Live Desktop, as its
 * Agent reports it (Unavailable in apps/agent/internal/desktop/platform.go).
 * The Dashboard and phone app explain each one. */
export const DESKTOP_UNAVAILABLE = [
  "wsl",
  "wayland",
  "no_display",
  "x11_unavailable",
  "not_console_user",
  "os_too_old",
  "unsupported_os",
  "agent_mode",
  "unavailable",
] as const;

export type DesktopUnavailable = (typeof DESKTOP_UNAVAILABLE)[number];
