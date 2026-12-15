// Relays requests from content scripts to the KPass native messaging host
// (~/.local/bin/kpass, registered by the KPass app), which talks to the
// running KPass app. The page URL sent to KPass always comes from the browser
// (sender.url), never from the page, so a page can't ask for another site's
// login.

const HOST = "com.benjih.kpass";

let port = null;
let nextId = 1;
const pending = new Map();

// A long-lived port keeps this service worker alive while KPass shows an
// approval prompt, which can take as long as the user needs.
function getPort() {
  if (port) {
    return port;
  }
  port = chrome.runtime.connectNative(HOST);
  port.onMessage.addListener((reply) => {
    const resolve = pending.get(reply && reply.id);
    if (resolve) {
      pending.delete(reply.id);
      resolve(reply);
    }
  });
  port.onDisconnect.addListener(() => {
    const message = (chrome.runtime.lastError && chrome.runtime.lastError.message) || "KPass disconnected";
    port = null;
    for (const resolve of pending.values()) {
      resolve({ ok: false, code: "no_host", error: message });
    }
    pending.clear();
  });
  return port;
}

function native(message) {
  return new Promise((resolve) => {
    const id = nextId++;
    pending.set(id, resolve);
    try {
      getPort().postMessage({ id, ...message });
    } catch (e) {
      pending.delete(id);
      port = null;
      resolve({ ok: false, code: "no_host", error: String(e) });
    }
  });
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  // Only our own content scripts, running in a tab.
  if (sender.id !== chrome.runtime.id || !sender.tab || !sender.url || !message) {
    return false;
  }
  const url = sender.url;
  let request;
  switch (message.type) {
    case "logins":
      request = { type: "logins", url };
      break;
    case "fill":
      request = { type: "fill", url, uuid: String(message.uuid || "") };
      break;
    case "open":
      request = { type: "open", url };
      break;
    default:
      return false;
  }
  native(request).then(sendResponse);
  return true; // respond asynchronously
});

// Toolbar button: bring KPass forward filtered to this site (or launch it).
chrome.action.onClicked.addListener((tab) => {
  native({ type: "open", url: (tab && tab.url) || "" });
});
