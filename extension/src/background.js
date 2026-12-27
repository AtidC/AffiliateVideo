const PRODUCT_CHANNEL = 'affiliate-video';
const LATEST_SNAPSHOT_KEY = 'latestShopeeSnapshot';
const externalPorts = new Set();

function sendSnapshot(port) {
  chrome.storage.local.get(LATEST_SNAPSHOT_KEY, (result) => {
    const snapshot = result[LATEST_SNAPSHOT_KEY];
    if (!snapshot) return;
    try {
      port.postMessage({
        type: 'PRODUCT_SNAPSHOT',
        snapshot,
      });
    } catch {
      externalPorts.delete(port);
    }
  });
}

function broadcast(snapshot) {
  externalPorts.forEach((port) => {
    try {
      port.postMessage({
        type: 'PRODUCT_SNAPSHOT',
        snapshot,
      });
    } catch {
      externalPorts.delete(port);
    }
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
  port.onMessage.addListener((message) => {
    if (message?.type === 'GET_LATEST_SNAPSHOT') {
      sendSnapshot(port);
    }
  });
  port.onDisconnect.addListener(() => externalPorts.delete(port));
});
