// A routine run's output as the Relay keeps it (its retainCommandOutput): for
// each command, a line such as "Command step 1 exited with code 0." and then
// what it printed, as "stdout:\n…" and "stderr:\n…" or "No command output.",
// the commands one after another, with a line of its own for a step that was
// skipped or sent a notification. The oldest part is cut when it grows too
// long. Anything else, such as an Arc routine's reply, is plain text. The
// Dashboard shows a run's result from it, and the Relay writes it into the
// routine's Arc conversation.

export type RoutineOutputPart =
  | {
      kind: "step" | "check" | "cleanup";
      /** The step's number; none for the acceptance check. */
      n?: number;
      exitCode: number;
      stdout: string;
      stderr: string;
      /** Whether it printed nothing at all. */
      silent: boolean;
      /** Why its output could not be kept, when it could not. */
      lost?: string;
    }
  | { kind: "text"; text: string };

export type RoutineOutput = { truncated: boolean; parts: RoutineOutputPart[] };

const HEADING =
  /^(?:Command step (\d+)|Goal verification|Cleanup step (\d+)) exited with code (-?\d+)\.$/;
/** A line the Relay adds for a step that did not run a command. */
const NOTE = /^Step \d+ (?:skipped|sent a notification): /;
/** Where each command's output, or a note, starts. */
const BOUNDARY =
  /^(?:(?:Command step \d+|Goal verification|Cleanup step \d+) exited with code -?\d+\.|Step \d+ (?:skipped|sent a notification): .*)$/gm;
const TRUNCATED = "[Earlier output truncated]\n";
const LOST = "Output could not be retained: ";

function printed(body: string) {
  const text = body.trim();
  if (!text || text === "No command output.") return { stdout: "", stderr: "", silent: true };
  if (text.startsWith(LOST))
    return { stdout: "", stderr: "", silent: false, lost: text.slice(LOST.length) };
  let stdout = "",
    stderr = "";
  if (text.startsWith("stdout:\n")) {
    const rest = text.slice("stdout:\n".length);
    const split = rest.indexOf("\nstderr:\n");
    stdout = split < 0 ? rest : rest.slice(0, split);
    stderr = split < 0 ? "" : rest.slice(split + "\nstderr:\n".length);
  } else if (text.startsWith("stderr:\n")) stderr = text.slice("stderr:\n".length);
  else stdout = text;
  return { stdout: stdout.trimEnd(), stderr: stderr.trimEnd(), silent: !stdout && !stderr };
}

/** Splits a run's output into what each command printed. */
export function readRoutineOutput(value: string | null | undefined): RoutineOutput | null {
  if (!value || !value.trim()) return null;
  const truncated = value.startsWith(TRUNCATED);
  const text = truncated ? value.slice(TRUNCATED.length) : value;
  const parts: RoutineOutputPart[] = [];
  const boundaries = [...text.matchAll(BOUNDARY)];
  const before = text.slice(0, boundaries[0]?.index ?? text.length).trim();
  if (before) parts.push({ kind: "text", text: before });
  boundaries.forEach((boundary, index) => {
    const line = boundary[0];
    const start = boundary.index! + line.length;
    const end = boundaries[index + 1]?.index ?? text.length;
    if (NOTE.test(line)) {
      parts.push({ kind: "text", text: (line + text.slice(start, end)).trim() });
      return;
    }
    const [, step, cleanup, code] = line.match(HEADING)!;
    parts.push({
      kind: step ? "step" : cleanup ? "cleanup" : "check",
      ...(step || cleanup ? { n: Number(step || cleanup) } : {}),
      exitCode: Number(code),
      ...printed(text.slice(start, end)),
    });
  });
  return { truncated, parts };
}
