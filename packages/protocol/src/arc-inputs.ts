export type ArcAttachment = {
  id: string;
  name: string;
  mimeType: string;
  size: number;
  kind: "image" | "document";
  width?: number;
  height?: number;
  truncated?: boolean;
};
export type ArcLocation = {
  label: string;
  latitude?: number;
  longitude?: number;
  accuracyMeters?: number;
  capturedAt?: string;
};
/**
 * What an Arc tool message carries while the step waits for its owner: an
 * action that sends, changes, deletes, runs a command or hands off work, in a
 * chat that has read outside content. The message's tool and arguments are
 * the exact action; kind, app and device say what it is in words.
 */
export type ArcActionApproval = {
  id: string;
  kind:
    "app_write" | "device" | "web_search" | "routine" | "delegation" | "memory" | "skill" | "other";
  expiresAt: string;
  app?: { provider: string; name: string; operation: string; description: string };
  device?: { id: string; tool: string; name: string | null };
};
