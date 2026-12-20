const PRODUCT_CHANNEL = 'affiliate-video';
const LATEST_SNAPSHOT_KEY = 'latestShopeeSnapshot';
const externalPorts = new Set();

function sendSnapshot(port) {
  chrome.storage.local.get(LATEST_SNAPSHOT_KEY, (result) => {
    const snapshot = result[LATEST_SNAPSHOT_KEY];
    if (snapshot) {
      port.postMessage({
        type: 'PRODUCT_SNAPSHOT',
        snapshot,
      });
    }
  });
}

function broadcast(snapshot) {
  externalPorts.forEach((port) => {
    port.postMessage({
      type: 'PRODUCT_SNAPSHOT',
      snapshot,
    });
  });
}

chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
  if (message?.type !== PRODUCT_CHANNEL || !message.snapshot) {
    return false;
  }

  chrome.storage.local.set(
    { [LATEST_SNAPSHOT_KEY]: message.snapshot },
    () => {
      broadcast(message.snapshot);
      sendResponse({ ok: true });
    },
  );
  return true;
});

chrome.runtime.onConnectExternal.addListener((port) => {
  if (port.name !== PRODUCT_CHANNEL) return;
  externalPorts.add(port);
  sendSnapshot(port);
  port.onDisconnect.addListener(() => externalPorts.delete(port));
});
