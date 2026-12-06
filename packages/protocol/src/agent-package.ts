// The Agent's npm package. From 0.9.1 every release is published as
// remotearc, and also as remotelink, the name all earlier releases have, so
// commands people already saved keep working. A command for an exact release
// before 0.9.1 can only name remotelink.

export const AGENT_PACKAGE = "remotearc";
export const LEGACY_AGENT_PACKAGE = "remotelink";

/** The first release published as remotearc. */
const FIRST_RELEASE = [0, 9, 1] as const;

/** The package that has this exact release (x.y.z). */
export function agentPackageAt(version: string) {
  const parts = version.split(".").map(Number);
  for (let i = 0; i < FIRST_RELEASE.length; i++) {
    if (parts[i]! !== FIRST_RELEASE[i]) {
      return parts[i]! > FIRST_RELEASE[i]! ? AGENT_PACKAGE : LEGACY_AGENT_PACKAGE;
    }
  }
  return AGENT_PACKAGE;
}

/** Starts the newest Agent with npx, on Windows or wherever Node.js 20+ is installed. */
export const AGENT_NPX_COMMAND = `npx ${AGENT_PACKAGE}@latest`;
