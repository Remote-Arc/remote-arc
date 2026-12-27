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
      /** ... with desktop_stream_limits_v1: the widest its streamed video may
       * be, in pixels, and the most frames a second. */
      max_width?: number;
      max_fps?: number;
    }
  | { type: "desktop_view"; action: "stop" }
  | { type: "desktop_view"; action: "options"; display: number; quality: DesktopViewQuality };
/** Viewer to Relay: this viewer draws changed regions (patches), and needs a
 * whole frame (key) because it has none or missed the one a frame names. */
export type DesktopViewerFramesMessage = { type: "frames"; patches?: boolean; key?: boolean };
export type DesktopViewQuality = "normal" | "low";
/** The best picture a plan gives Live Desktop's video: up to 1280 pixels wide
 * and 30 frames a second, 1920 and 30, or 2560 and 60. */
export type LiveDesktopQuality = "720p" | "1080p" | "2k";
/** A pointer position as fractions (0 to 1) of the frame's display. */
export type DesktopPointer = { x: number; y: number };
/** Who holds the one system pointer: RemoteArc's AI or the person. */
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
/** Why a computer's screen cannot be used: this user's own screen is locked
 * (screen), another person is signed in at it (other_user), or nobody is
 * (login_window). Keep in step with apps/agent/internal/desktop/lock.go. */
export const DESKTOP_LOCK_REASONS = ["screen", "other_user", "login_window"] as const;
export type DesktopLockReason = (typeof DESKTOP_LOCK_REASONS)[number];
/** The locks a live frame may show: this user's own lock screen, and a Mac's
 * login window, which the login window helper shows to this user's Agent
 * when nobody is signed in. Another person's session is never shown. */
export const DESKTOP_PICTURE_LOCKS = ["screen", "login_window"] as const;
export type DesktopPictureLock = (typeof DESKTOP_PICTURE_LOCKS)[number];
/** What a masked window is (the Agent's protected.go). Live Desktop shows
 * the owner their whole screen, so masks reach a viewer only from an older
 * Agent; an AI's results list them in the same words. */
export const DESKTOP_MASKED_KINDS = [
  "system_security_prompt",
  "password_manager",
  "lock_screen",
  "security_app",
] as const;
export type DesktopMaskedKind = (typeof DESKTOP_MASKED_KINDS)[number];
/** One masked window in a live frame: what it is, its app as the Agent names
 * it, and where, in fractions (0 to 1) of the frame's display. */
export type DesktopMaskedArea = {
  kind: DesktopMaskedKind;
  app: string;
  x: number;
  y: number;
  w: number;
  h: number;
};
export type DesktopFrameMessage = {
  type: "desktop_frame";
  state: "live" | "locked" | "unsupported" | "error";
  /** Why the screen is locked: with state "locked" (no pixels), and with a
   * live frame that shows this user's own lock screen ("screen") or the
   * login window ("login_window"). */
  lock?: DesktopLockReason;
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
  /** What each mask hides and where, for the view to label it. */
  masked?: DesktopMaskedArea[];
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

/** How long nobody may use Live Desktop before its picture is lowered, in
 * minutes: what a person may choose for their account. There is no "never". */
export const LIVE_AWAY_MINUTES = [5, 15] as const;
export type LiveAwayMinutes = (typeof LIVE_AWAY_MINUTES)[number];
export const DEFAULT_LIVE_AWAY_MINUTES: LiveAwayMinutes = 5;

/** Relay to viewer: the picture is lowered because nobody has used the view
 * for that long, or is back. A viewer from before this ignores it. */
export type LiveAwayMessage = { type: "live_away"; away: boolean };
/** Relay to a viewer: the computer's connection ended, for a moment (it is paused or
 * resumed, or its line changed) or for longer, or is back. `paused`: it is connected and
 * paused, with an Agent that shows nothing then, so the view waits until it is resumed.
 * A viewer from before this ignores it. */
export type LiveComputerMessage = { type: "live_computer"; away: boolean; paused?: true };
/** Viewer to Relay, every 10 seconds and at once when the owner is back:
 * whether they used the view since the last one. */
export type LivePingMessage = { type: "ping"; active: boolean };

/** An Agent with this keeps its owner's Live Desktop while the computer is paused:
 * AI gets nothing, and none of its tools are loaded. */
export const LIVE_WHILE_PAUSED = "desktop_view_while_paused_v1";

/** Relay to a viewer when it joins, and when the owner changes the switch:
 * whether it may use the mouse and keyboard, and pause or resume the AI. */
export type LiveHelloMessage = {
  type: "live_hello";
  control: boolean;
  ai_control: boolean;
  /** The owner keeps AI from this screen: only they see it. */
  ai_sees?: false;
  /** The computer is paused: AI has nothing of it, and restart and shut down wait until
   * the owner resumes it. */
  paused?: true;
  /** This viewer may play the picture as video (video_start). */
  video?: boolean;
  /** Video is on offer again after a time without it (the owner signed in
   * at a Mac's login window, or came back to their session): a viewer that
   * already played or tried it may start it once more. */
  video_again?: boolean;
  /** The best picture the plan gives the video, where that is less than 2k. A
   * viewer from before this ignores it; the Relay holds the picture itself. */
  quality_limit?: Exclude<LiveDesktopQuality, "2k">;
  /** ... because the plan is still a trial, and what it gives once it is paid. */
  quality_after?: LiveDesktopQuality;
  /** Minutes without anyone using the view until its picture is lowered, where
   * the account did not keep the default 5. */
  away_minutes?: LiveAwayMinutes;
  /** The owner can lock and unlock this computer's screen from here. */
  screen_lock?: boolean;
  /** ... and, while another account has the screen (lock "other_user"),
   * Unlock opens the owner's own screen beside theirs (a multi-user Mac). */
  own_session?: boolean;
  /** What the owner can do to this computer's power from here. */
  power?: DesktopPowerAction[];
  /** The owner only confirms it, with no password (a Windows computer). */
  power_confirm?: boolean;
  /** After a restart the computer stays offline until someone signs in at
   * it, so Live Desktop says so before the owner confirms. */
  restart_offline?: boolean;
  /** ... and the owner can set it up from here, with its password, to come
   * back by itself (POST /api/devices/:id/desktop-restart-setup). */
  restart_setup?: boolean;
};

/** Restart computer and Shut down computer in Live Desktop. */
export type DesktopPowerAction = "restart" | "shutdown";

/** Live Desktop video signaling (docs/live-computer.md). The Relay brokers
 * one video publication per computer through the Realtime SFU; video never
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
 * conversation, Arc, a routine, an Agent Orchestration agent or a voice
 * command the owner said in Live Desktop. */
export const DESKTOP_CALLER_KINDS = ["conversation", "arc", "routine", "agent", "voice"] as const;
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

/** POST /api/devices/:id/desktop-unlock (docs/live-computer.md): the owner
 * unlocks this user's own lock screen from Live Desktop. An empty body asks
 * the computer for a key made for this one request; the browser encrypts the
 * password to it (as one-time secrets do) and sends the result with the
 * handle, so the Relay never sees the password. No AI can call it. */
export type DesktopUnlockPrepared = { handle: string; public_key: string; expires_at: string };
export type DesktopUnlockRequest = { handle: string; epk: string; iv: string; ciphertext: string };
export type DesktopUnlockResult = { ok: true; unlocked: true; was_locked: boolean };
/** POST /api/devices/:id/desktop-lock: the owner locked the screen. */
export type DesktopLockResult = { ok: true; locked: true; was_locked: boolean };
/** POST /api/devices/:id/desktop-restart and desktop-shutdown: as unlocking,
 * an empty body gets a key and the sealed password then starts it. The
 * computer restarts or shuts down in_seconds later. */
export type DesktopPowerResult = { ok: true; action: DesktopPowerAction; in_seconds: number };
/** POST /api/devices/:id/desktop-restart-setup: as restarting, with a key
 * and then the sealed password; the computer now comes back to RemoteArc
 * by itself after a restart. */
export type DesktopRestartSetupResult = { ok: true; set_up: true };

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
