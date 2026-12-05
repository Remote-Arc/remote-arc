// Sharing a computer with another Remote Arc account (Devices, the ⋮ menu on
// a computer). The owner picks one access level per person. The Relay lets that
// person's own AI use only the level's tools, and only where the computer's own
// settings allow them too: Trusted Locations, protected paths and switched-off
// tools still apply, and nothing outside the owner's Trusted Locations is
// written, since there is no approval to ask for.

export const DEVICE_SHARE_ACCESS = ["read", "edit", "run"] as const;
export type DeviceShareAccess = (typeof DEVICE_SHARE_ACCESS)[number];

const READ_TOOLS = [
  "list_directory",
  "read_file",
  "read_binary_file",
  "get_file_info",
  "list_processes",
] as const;
const EDIT_TOOLS = [...READ_TOOLS, "write_file", "edit_block", "undo_last_change"] as const;
const RUN_TOOLS = [
  ...EDIT_TOOLS,
  "start_process",
  "process_status",
  "process_output",
  "stop_process",
] as const;

/**
 * The device tools each access level allows. Desktop control, browser tasks,
 * background tasks, file transfers and Agent Orchestration stay with the owner.
 */
export const DEVICE_SHARE_TOOLS: Record<DeviceShareAccess, readonly string[]> = {
  read: READ_TOOLS,
  edit: EDIT_TOOLS,
  run: RUN_TOOLS,
};

export const isDeviceShareAccess = (value: unknown): value is DeviceShareAccess =>
  typeof value === "string" && (DEVICE_SHARE_ACCESS as readonly string[]).includes(value);

/** People one computer can be shared with at once, waiting invitations included. */
export const DEVICE_SHARE_LIMIT = 10;

/** A person the owner shared one of their computers with. */
export type OutgoingDeviceShare = {
  id: string;
  device_id: string;
  /** The address the owner invited. */
  email: string;
  /** The account's name, once the invitation is accepted. */
  name: string | null;
  access: DeviceShareAccess;
  status: "pending" | "accepted" | "declined";
  created_at: string;
  accepted_at: string | null;
  last_used_at: string | null;
};

/** Someone else's computer shared with this account: an invitation, or accepted. */
export type IncomingDeviceShare = {
  id: string;
  status: "pending" | "accepted";
  access: DeviceShareAccess;
  created_at: string;
  accepted_at: string | null;
  owner: { name: string | null; email: string };
  device: {
    id: string;
    name: string;
    platform: string;
    /** Shown once the invitation is accepted. */
    hostname: string | null;
    /** null until the invitation is accepted. */
    status: "online" | "offline" | null;
  };
};

/** GET /api/device-shares */
export type DeviceSharesResponse = {
  outgoing: OutgoingDeviceShare[];
  incoming: IncomingDeviceShare[];
};
