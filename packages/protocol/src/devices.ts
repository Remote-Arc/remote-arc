// The computer record GET /api/devices and /api/status return, shared by the
// Dashboard and the mobile app, and what a computer's Agent says about itself
// when it connects (DeviceMetadata).
import type { DesktopUnavailable } from "./desktop-view.js";

/** The platform a paired Chrome extension reports. */
export const BROWSER_PLATFORM = "browser";
/**
 * What a paired device is. A computer runs the Agent: commands, files, coding
 * agents and routines, and it counts toward the plan's computers. A browser is
 * the Chrome extension: shared tabs and allowed sites only, and it never counts
 * as a computer. Every device that is not a browser is a computer.
 */
export type DeviceKind = "computer" | "browser";
export const deviceKind = (device: { platform?: string | null }): DeviceKind =>
  device.platform === BROWSER_PLATFORM ? "browser" : "computer";
export const isComputer = (device: { platform?: string | null }) =>
  deviceKind(device) === "computer";
/** What a browser lets an AI read: its tabs and the pages they show. */
export const BROWSER_READ_TOOLS = [
  "browser_list_tabs",
  "browser_get_current_tab",
  "browser_read_page",
  "browser_get_selected_text",
  "browser_extract_links",
  "browser_extract_table",
] as const;
/**
 * Everything a browser can be allowed: reading pages, then clicking, filling
 * in forms and opening tabs on sites the person allowed in Chrome. Opening
 * tabs and page actions follow the click switch (device-permission.ts). A
 * newly paired browser starts with all of it.
 */
export const BROWSER_DEVICE_TOOLS = [
  ...BROWSER_READ_TOOLS,
  "browser_click",
  "browser_fill",
  "browser_open_tab",
  "browser_act",
] as const;
/**
 * start_process runs a command, and these check, read and stop the commands it
 * started in the background. They are part of the terminal: allowed wherever
 * start_process is, with no switch of their own.
 */
export const TERMINAL_PROCESS_TOOLS = ["process_status", "process_output", "stop_process"] as const;
export const followsTerminal = (tool: string) =>
  (TERMINAL_PROCESS_TOOLS as readonly string[]).includes(tool);
export type DeviceTaskPermissions = {
  background_tasks: boolean;
  scheduled_tasks: boolean;
  adaptive_agent: boolean;
  source_agent: boolean;
  keep_awake: boolean;
};
/** One local disk a computer's Agent reports: its mount point or drive letter. */
export type DeviceDisk = { name: string; totalMB: number; availableMB: number; system?: boolean };
/** A laptop's battery. */
export type DeviceBattery = { percent: number; pluggedIn: boolean };
/** What a computer is, as its Agent reports it. */
export type DeviceSystem = { os?: string; cpu?: string; cpuCores?: number; bootedAt?: string };
export type Device = {
  connection_state?: "connected" | "stale" | null;
  execution_health?: "response_unknown" | "observed" | "unknown";
  execution_last_timeout_at?: string | null;
  execution_last_success_at?: string | null;
  capacity?: {
    observedAt: string;
    cpuPercent?: number;
    memoryAvailableMB: number;
    memoryTotalMB: number;
    managedProcesses?: number;
    disks?: DeviceDisk[];
    battery?: DeviceBattery;
  };
  system?: DeviceSystem | null;
  id: string;
  name: string;
  /** computer or browser, from the platform (deviceKind). */
  kind?: DeviceKind;
  platform: string;
  arch: string | null;
  hostname: string | null;
  created_at: string;
  last_seen: string | null;
  status: "online" | "offline";
  tools: string[];
  available_tools?: string[];
  allowed_tools?: string[] | null;
  workspace_roots?: string[];
  sensitive_paths?: string[];
  sensitive_allow_paths?: string[];
  protect_sensitive_paths?: boolean;
  undo_enabled?: boolean;
  /** The owner allowed AI terminal commands to shut down or restart this computer. */
  allow_power_commands?: boolean;
  /** The Agent honours allow_power_commands (power_commands_v1). */
  power_commands_available?: boolean;
  policy_enforcement_available?: boolean;
  undo_history_available?: boolean;
  /** The Agent can list folders, which choosing a trusted folder needs. */
  folder_browse_available?: boolean;
  background_agent_available?: boolean;
  background_recovery_available?: boolean;
  stop_agent_available?: boolean;
  pause_agent_available?: boolean;
  /** A Linux Agent running as its background service can install a newer release itself. */
  agent_update_available?: boolean;
  /** Live Desktop is on and this Agent can stream its screen to the owner. */
  live_view_available?: boolean;
  /** The owner allowed using this computer's mouse and keyboard from Live Desktop. */
  allow_live_control?: boolean;
  /** The owner lets Arc, routines and Agent Orchestration use this computer's
   * desktop when nobody is watching, without asking each time. Off by default. */
  allow_unattended_desktop?: boolean;
  /** Live Desktop is on and this Agent takes input from it and can pause its AI. */
  live_control_available?: boolean;
  /** Live Desktop can unlock this user's own lock screen (a Mac's Agent). */
  desktop_unlock_available?: boolean;
  /** Live Desktop can restart this computer (it may stay offline after,
   * until someone signs in at it: Live Desktop's hello says so). */
  desktop_restart_available?: boolean;
  /** Live Desktop can set this computer up, with its password, to come back
   * by itself after a restart, where it would stay offline (a Mac). */
  desktop_restart_setup_available?: boolean;
  /** Live Desktop can shut this computer down. */
  desktop_shutdown_available?: boolean;
  /** Restarting and shutting down need only the owner's confirmation, not
   * the computer's password (a Windows computer). */
  desktop_power_confirm?: boolean;
  /** desktop_act opens and quits apps and runs batches of actions. */
  desktop_actions_available?: boolean;
  /** Why this online computer offers no desktop control (Wayland, WSL, ...); null when it does or is not known. */
  desktop_unavailable?: DesktopUnavailable | null;
  execution_paused?: boolean;
  background_guard_active?: boolean;
  background_guard_pid?: number | null;
  execution_mode?: string | null;
  background_enabled?: boolean | null;
  background_service?: string | null;
  recovery_bundle_version?: string | null;
  background_seen_at?: string | null;
  background_active?: boolean;
  background_pid?: number | null;
  background_agent_version?: string | null;
  background_connected_at?: string | null;
  agent_version?: string | null;
  /**
   * The newer Agent release this computer can update to: the release of the
   * owner's update channel, or the newest one when it runs an archived release
   * (release-channel.ts). Null when it runs that release or a newer one, or its
   * version is unknown. Whether the update can start remotely is
   * agent_update_available.
   */
  agent_update_version?: string | null;
  /** The running release as Latest, LTS or Archived; null for a plain or unknown one. */
  agent_release_status?: "latest" | "lts" | "archived" | null;
  agent_pid?: number | null;
  connected_at?: string | null;
  automation_permissions?: DeviceTaskPermissions;
  keep_awake_available?: boolean;
  /** Beyond the plan's computer limit: still paired, but not connected. */
  plan_paused?: boolean;
  /** Place in the order that decides which computers stay active. */
  plan_position?: number | null;
  computer_limit?: number | null;
};

/** What a computer's Agent says about itself in its hello and status updates. */
export type DeviceMetadata = {
  id: string;
  name: string;
  platform: string;
  arch?: string;
  hostname?: string;
  agentVersion: string;
  /** One-way hash of the computer's OS identifier; absent from older Agents. */
  machineHash?: string;
  pid?: number;
  backgroundProcess?: boolean;
  executionPaused?: boolean;
  recoveryEnabled?: boolean;
  supervisorActive?: boolean;
  supervisorPid?: number | null;
  supervisorService?: string;
  recoveryVersion?: string | null;
  connectionSequence?: number;
  connectedAt?: string;
  lastSeen?: string;
  capacity?: {
    observedAt: string;
    memoryTotalMB: number;
    memoryAvailableMB: number;
    cpuPercent?: number;
    managedProcesses?: number;
    /** Background tasks only (start_process background=true), from Agents that report it. */
    backgroundProcesses?: number;
    disks?: DeviceDisk[];
    /** Absent on a computer without a battery. */
    battery?: DeviceBattery;
  } | null;
  system?: DeviceSystem | null;
};
