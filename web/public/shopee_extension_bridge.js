(function () {
  const CHANNEL = 'affiliate-video';
  let port;
  let currentExtensionId;
  let currentCallback;
  let reconnectTimer;
  let listenersAttached = false;

  function clearReconnectTimer() {
    if (reconnectTimer !== undefined) {
      globalThis.clearTimeout(reconnectTimer);
      reconnectTimer = undefined;
    }
  }

  function closePort() {
    const previous = port;
    port = undefined;
    if (previous) {
      try {
        previous.disconnect();
      } catch {
        // Ignore errors when closing an already-dead port.
      }
    }
  }

  function openPort(reportErrors) {
    if (!currentExtensionId || !currentCallback) return;
    if (!globalThis.chrome?.runtime?.connect) {
      if (reportErrors) {
        currentCallback(JSON.stringify({
          type: 'ERROR',
          error: 'chrome_runtime_unavailable',
        }));
      }
      return;
    }

    closePort();
    try {
      const nextPort = chrome.runtime.connect(currentExtensionId, { name: CHANNEL });
      port = nextPort;
      nextPort.onMessage.addListener((message) => {
        currentCallback?.(JSON.stringify(message));
      });
      nextPort.onDisconnect.addListener(() => {
        if (port !== nextPort) return;
        port = undefined;
        // Normal MV3 service worker sleep disconnects idle ports without
        // meaning the extension broke; only surface errors on initial connect
        // or missing/unconnectable extension.
        const error = chrome.runtime.lastError;
        if (reportErrors && error) {
          currentCallback?.(JSON.stringify({
            type: 'ERROR',
            error: error.message,
          }));
        }
      });
    } catch (error) {
      if (reportErrors) {
        currentCallback?.(JSON.stringify({
          type: 'ERROR',
          error: error.message,
        }));
      }
    }
  }

  // Re-opening the port wakes a sleeping MV3 service worker and causes
  // background.js to immediately push the latest stored Shopee snapshot.
  function scheduleSyncOnReturn() {
    if (!currentExtensionId || !currentCallback) return;
    if (globalThis.document?.visibilityState === 'hidden') return;
    clearReconnectTimer();
    reconnectTimer = globalThis.setTimeout(() => {
      reconnectTimer = undefined;
      openPort(false);
    }, 200);
  }

  function attachReturnListeners() {
    if (listenersAttached) return;
    listenersAttached = true;
    globalThis.document?.addEventListener?.('visibilitychange', scheduleSyncOnReturn);
    globalThis.addEventListener?.('focus', scheduleSyncOnReturn);
  }

  function detachReturnListeners() {
    if (!listenersAttached) return;
    listenersAttached = false;
    globalThis.document?.removeEventListener?.('visibilitychange', scheduleSyncOnReturn);
    globalThis.removeEventListener?.('focus', scheduleSyncOnReturn);
  }

  function connect(extensionId, callback) {
    currentExtensionId = extensionId;
    currentCallback = callback;
    if (!globalThis.chrome?.runtime?.connect) {
      callback(JSON.stringify({
        type: 'ERROR',
        error: 'chrome_runtime_unavailable',
      }));
      return;
    }
    attachReturnListeners();
    openPort(true);
  }

  function disconnect() {
    clearReconnectTimer();
    detachReturnListeners();
    currentExtensionId = undefined;
    currentCallback = undefined;
    closePort();
  }

  // connect() throws when the extension id is unknown/not connectable from
  // this origin. When it IS installed, connect() succeeds but our own
  // port.disconnect() does NOT fire our own onDisconnect listener, so we
  // must resolve "installed" synchronously right after a successful connect.
  function checkInstalled(extensionId, callback) {
    if (!globalThis.chrome?.runtime?.connect) {
      callback(JSON.stringify({ installed: false }));
      return;
    }

    let probe;
    try {
      probe = chrome.runtime.connect(extensionId, { name: CHANNEL });
    } catch (error) {
      callback(JSON.stringify({ installed: false, error: error.message }));
      return;
    }

    // Connected successfully -> the extension is installed and listening.
    // Disconnect the probe immediately; do not rely on onDisconnect.
    probe.disconnect();
    callback(JSON.stringify({ installed: true }));
  }

  globalThis.shopeeExtensionBridge = { connect, disconnect, checkInstalled };
})();
