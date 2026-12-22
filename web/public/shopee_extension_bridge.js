(function () {
  const CHANNEL = 'affiliate-video';
  let port;

  function connect(extensionId, callback) {
    if (!globalThis.chrome?.runtime?.connect) {
      callback(JSON.stringify({
        type: 'ERROR',
        error: 'chrome_runtime_unavailable',
      }));
      return;
    }

    try {
      port = chrome.runtime.connect(extensionId, { name: CHANNEL });
      port.onMessage.addListener((message) => {
        callback(JSON.stringify(message));
      });
      port.onDisconnect.addListener(() => {
        const error = chrome.runtime.lastError;
        if (error) {
          callback(JSON.stringify({
            type: 'ERROR',
            error: error.message,
          }));
        }
      });
    } catch (error) {
      callback(JSON.stringify({
        type: 'ERROR',
        error: error.message,
      }));
    }
  }

  function disconnect() {
    port?.disconnect();
    port = undefined;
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
