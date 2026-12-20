// Pairing this browser with a RemoteArc account: the account page opens in a
// new tab, and the device token is stored once the user approves there.

const API_ORIGIN = "https://mcp.remotearc.app";

let pairingTimer = null;

export async function startPairing(connect) {
  const deviceName = "Chrome Browser";
  const response = await fetch(API_ORIGIN + "/api/device/start", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      device_name: deviceName,
      platform: "browser",
      arch: "chrome",
      hostname: "chrome-extension",
    }),
  });

  if (!response.ok) throw new Error("Could not start RemoteArc pairing.");

  const pair = await response.json();
  await chrome.tabs.create({ url: pair.verification_uri_complete });

  clearInterval(pairingTimer);
  pairingTimer = setInterval(
    async () => {
      const tokenResponse = await fetch(API_ORIGIN + "/api/device/token", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          device_code: pair.device_code,
          device_secret: pair.device_secret,
        }),
      }).catch(() => null);

      if (!tokenResponse || tokenResponse.status === 428) return;

      if (!tokenResponse.ok) {
        clearInterval(pairingTimer);
        pairingTimer = null;
        return;
      }

      const token = await tokenResponse.json();
      clearInterval(pairingTimer);
      pairingTimer = null;

      await chrome.storage.local.set({
        deviceId: token.device_id,
        deviceToken: token.device_token,
        relayUrl: token.relay_url,
        deviceName,
      });
      await connect();
    },
    Math.max(2000, Number(pair.interval || 2) * 1000),
  );

  return { ok: true };
}
