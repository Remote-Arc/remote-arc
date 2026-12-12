// One connection owns its listeners, timers, clock offset and in-flight results.
// A late close or a completed call from an old socket must not touch its successor.
const HEARTBEAT_MS = 20_000;
const SILENCE_MS = 65_000;

export function createRelayConnection(credentials, hello, execute) {
  let generation = 0;
  let current;
  let retry;
  let failures = 0;

  function schedule() {
    const ceiling = Math.min(20_000, 2 ** Math.min(failures++, 5) * 1000);
    retry = setTimeout(
      () => {
        retry = undefined;
        connect().catch(() => undefined);
      },
      Math.floor(ceiling * (0.5 + Math.random() / 2)),
    );
  }

  function disconnect() {
    generation++;
    clearTimeout(retry);
    retry = undefined;
    current?.stop(false);
    failures = 0;
  }

  async function connect() {
    if (current || retry !== undefined) return;
    const attempt = ++generation;
    let creds;
    let socket;
    try {
      creds = await credentials();
      if (attempt !== generation || !creds.deviceId || !creds.deviceToken || !creds.relayUrl)
        return;
      socket = new WebSocket(new URL("/agent", creds.relayUrl).href, [
        "remotearc",
        "token." + creds.deviceToken,
      ]);
    } catch (error) {
      if (attempt === generation) schedule();
      throw error;
    }

    let lastSignal = Date.now();
    let offset = 0;
    const active = () => current?.socket === socket;
    const stale = () => Date.now() < lastSignal || Date.now() - lastSignal >= SILENCE_MS;
    const stop = (reconnect = true) => {
      if (!active()) return;
      current = undefined;
      clearInterval(heartbeat);
      if (socket.readyState < WebSocket.CLOSING) socket.close();
      if (reconnect) schedule();
    };
    function send(frame) {
      if (!active() || socket.readyState !== WebSocket.OPEN) return;
      try {
        socket.send(JSON.stringify(frame));
      } catch {
        stop();
      }
    }

    const heartbeat = setInterval(() => {
      if (socket.readyState !== WebSocket.OPEN || stale()) return stop();
      send({ type: "ping", at: Date.now() });
    }, HEARTBEAT_MS);
    current = { socket, stop };
    socket.addEventListener("open", () => {
      if (!active()) return;
      if (stale()) return stop();
      send(hello(creds));
    });
    socket.addEventListener("close", () => stop());
    socket.addEventListener("error", () => stop());
    socket.addEventListener("message", async (event) => {
      if (!active()) return;
      if (stale()) return stop();
      let message;
      try {
        message = JSON.parse(event.data);
      } catch {
        return;
      }
      if (message?.type === "clock" && Number.isFinite(message.now)) {
        offset = message.now - Date.now();
        lastSignal = Date.now();
        return;
      }
      if (message?.type === "pong") {
        lastSignal = Date.now();
        failures = 0;
        return;
      }
      if (message?.type === "probe" && typeof message.id === "string") {
        send({ type: "probe_ack", id: message.id });
        return;
      }
      if (message?.type !== "call" || !message.id) return;

      const deadline =
        message.expires_at === undefined
          ? Infinity
          : typeof message.expires_at === "string"
            ? Date.parse(message.expires_at)
            : NaN;
      function assertLive() {
        if (
          !active() ||
          socket.readyState !== WebSocket.OPEN ||
          stale() ||
          !(Date.now() + offset < deadline)
        )
          throw new Error("DEVICE_CALL_EXPIRED: The browser request is no longer active.");
      }
      const reply = { type: "result", id: message.id };
      try {
        assertLive();
        reply.result = await execute(
          message.tool,
          message.arguments || {},
          message.policy || {},
          assertLive,
        );
      } catch (error) {
        reply.error = error instanceof Error ? error.message : String(error);
      }
      send(reply);
    });
  }
  return {
    connect,
    disconnect,
    connected: () => !!current && current.socket.readyState === WebSocket.OPEN,
  };
}
