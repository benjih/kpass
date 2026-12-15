// Shows a KPass button on focused password fields. Clicking it lists the
// matching logins from KPass; choosing one asks KPass (which prompts you to
// approve) for the password and fills the form.
//
// All UI lives in a closed shadow root so the page can't style or read it,
// and only real (trusted) clicks are acted on.

(() => {
  if (window.__kpassContentLoaded) {
    return;
  }
  window.__kpassContentLoaded = true;

  const ICON = `<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">
    <path fill="currentColor" d="M7 14a2 2 0 1 1 0-4 2 2 0 0 1 0 4zm5.65-4A6 6 0 1 0 12.65 14H17v4h4v-4h2v-4H12.65z"/></svg>`;

  const STYLE = `
    :host { all: initial; }
    [hidden] { display: none !important; }
    .button {
      position: fixed; z-index: 2147483647; width: 22px; height: 22px;
      display: flex; align-items: center; justify-content: center;
      border: none; border-radius: 4px; padding: 0; cursor: pointer;
      background: #3d6bbf; color: #fff; box-shadow: 0 1px 3px rgba(0,0,0,.3);
    }
    .button:hover { background: #2f56a0; }
    .menu {
      position: fixed; z-index: 2147483647; min-width: 240px; max-width: 360px;
      max-height: 280px; overflow-y: auto;
      background: #fff; color: #222; border: 1px solid #c8c8c8; border-radius: 6px;
      box-shadow: 0 4px 16px rgba(0,0,0,.2);
      font: 13px/1.4 system-ui, sans-serif; padding: 4px 0;
    }
    .item { display: block; width: 100%; text-align: left; border: none; background: none;
      padding: 6px 12px; cursor: pointer; font: inherit; color: inherit; }
    .item:hover, .item:focus { background: #e8eefa; outline: none; }
    .title { font-weight: 600; }
    .user { color: #666; font-size: 12px; }
    .note { padding: 6px 12px; color: #444; }
    .action { color: #3d6bbf; font-weight: 600; }
    @media (prefers-color-scheme: dark) {
      .menu { background: #2a2e32; color: #eee; border-color: #444; }
      .item:hover, .item:focus { background: #3a4a66; }
      .user, .note { color: #bbb; }
      .action { color: #8fb0ff; }
    }`;

  const host = document.createElement("kpass-overlay");
  const shadow = host.attachShadow({ mode: "closed" });
  shadow.innerHTML = `<style>${STYLE}</style>`;

  const button = document.createElement("button");
  button.className = "button";
  button.type = "button";
  button.title = "Fill with KPass";
  button.innerHTML = ICON;
  button.hidden = true;
  shadow.appendChild(button);

  const menu = document.createElement("div");
  menu.className = "menu";
  menu.hidden = true;
  shadow.appendChild(menu);

  let field = null; // the password field the UI is attached to

  function attach() {
    if (!host.isConnected) {
      document.documentElement.appendChild(host);
    }
  }

  function isPasswordField(el) {
    return el instanceof HTMLInputElement && el.type === "password" && !el.disabled && !el.readOnly;
  }

  function position() {
    if (!field || !field.isConnected) {
      hideAll();
      return;
    }
    const r = field.getBoundingClientRect();
    if (r.width === 0 || r.height === 0) {
      hideAll();
      return;
    }
    const size = 22;
    button.style.left = `${Math.max(0, r.right - size - 4)}px`;
    button.style.top = `${r.top + (r.height - size) / 2}px`;
    menu.style.left = `${Math.max(0, r.left)}px`;
    menu.style.top = `${r.bottom + 2}px`;
    menu.style.minWidth = `${Math.max(240, r.width)}px`;
  }

  // document.activeElement stops at shadow hosts; follow them down so fields
  // inside web components are recognised as focused.
  function deepActiveElement() {
    let el = document.activeElement;
    while (el && el.shadowRoot && el.shadowRoot.activeElement) {
      el = el.shadowRoot.activeElement;
    }
    return el;
  }

  function hideAll() {
    button.hidden = true;
    menu.hidden = true;
    field = null;
  }

  function showButton(el) {
    attach();
    field = el;
    menu.hidden = true;
    button.hidden = false;
    position();
  }

  // Keep focus in the page field when interacting with our UI.
  shadow.addEventListener("mousedown", (e) => e.preventDefault());

  document.addEventListener(
    "focusin",
    (e) => {
      const el = e.composedPath ? e.composedPath()[0] : e.target;
      if (isPasswordField(el)) {
        showButton(el);
      }
    },
    true
  );

  document.addEventListener(
    "focusout",
    () => {
      // Let a click on our UI land first; it keeps focus via preventDefault.
      setTimeout(() => {
        if (field && deepActiveElement() !== field && menu.hidden) {
          hideAll();
        }
      }, 150);
    },
    true
  );

  document.addEventListener(
    "mousedown",
    (e) => {
      if (!menu.hidden && !e.composedPath().includes(host)) {
        menu.hidden = true;
      }
    },
    true
  );

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !menu.hidden) {
      menu.hidden = true;
    }
  });

  window.addEventListener("scroll", position, true);
  window.addEventListener("resize", position);

  function send(message) {
    return new Promise((resolve) => {
      try {
        chrome.runtime.sendMessage(message, (reply) => {
          if (chrome.runtime.lastError || !reply) {
            resolve({ ok: false, code: "no_host", error: "KPass extension error" });
          } else {
            resolve(reply);
          }
        });
      } catch (e) {
        // The extension was reloaded; this content script is orphaned.
        resolve({ ok: false, code: "no_host", error: "Reload the page to use KPass" });
      }
    });
  }

  function clearMenu() {
    while (menu.firstChild) {
      menu.removeChild(menu.firstChild);
    }
  }

  function note(text) {
    const div = document.createElement("div");
    div.className = "note";
    div.textContent = text;
    menu.appendChild(div);
  }

  function item(build, onClick) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "item";
    build(b);
    b.addEventListener("click", (e) => {
      if (e.isTrusted) {
        onClick();
      }
    });
    menu.appendChild(b);
    return b;
  }

  function openKPassItem(label) {
    item(
      (b) => {
        b.classList.add("action");
        b.textContent = label;
      },
      async () => {
        await send({ type: "open" });
        menu.hidden = true;
      }
    );
  }

  function showMessage(reply) {
    clearMenu();
    switch (reply.code) {
      case "not_running":
        note("KPass isn't running.");
        openKPassItem("Open KPass");
        break;
      case "locked":
        note("KPass is locked. Unlock it, then click the KPass button again.");
        openKPassItem("Show KPass");
        break;
      case "denied":
        note("Denied in KPass.");
        break;
      case "no_host":
        note("Can't reach KPass. Open the KPass app once so it can set up browser support, then restart the browser.");
        break;
      default:
        note(reply.error || "Something went wrong.");
    }
    menu.hidden = false;
    position();
  }

  async function showLogins() {
    if (!field) {
      return;
    }
    clearMenu();
    note("Asking KPass…");
    menu.hidden = false;
    position();

    const reply = await send({ type: "logins" });
    if (!reply.ok) {
      showMessage(reply);
      return;
    }
    clearMenu();
    const logins = Array.isArray(reply.logins) ? reply.logins : [];
    if (logins.length === 0) {
      note(`No logins for ${location.hostname} in KPass.`);
      openKPassItem("Open KPass");
      return;
    }
    for (const login of logins) {
      item(
        (b) => {
          const title = document.createElement("div");
          title.className = "title";
          title.textContent = login.title || "(untitled)";
          b.appendChild(title);
          if (login.username) {
            const user = document.createElement("div");
            user.className = "user";
            user.textContent = login.username;
            b.appendChild(user);
          }
        },
        () => fill(login.uuid)
      );
    }
  }

  async function fill(uuid) {
    const target = field;
    clearMenu();
    note("Approve the request in KPass…");
    const reply = await send({ type: "fill", uuid });
    if (!reply.ok) {
      showMessage(reply);
      return;
    }
    if (target && target.isConnected) {
      const user = findUsernameField(target);
      if (user && reply.username) {
        setValue(user, reply.username);
      }
      setValue(target, reply.password);
      target.focus();
    }
    menu.hidden = true;
  }

  button.addEventListener("click", (e) => {
    if (!e.isTrusted) {
      return;
    }
    if (menu.hidden) {
      showLogins();
    } else {
      menu.hidden = true;
    }
  });

  // The username field is the nearest visible text-like input before the
  // password field, within the same form when there is one.
  function findUsernameField(password) {
    const scope = password.form || document;
    const inputs = Array.from(scope.querySelectorAll("input"));
    const idx = inputs.indexOf(password);
    const candidates = idx >= 0 ? inputs.slice(0, idx).reverse() : [];
    const byAutocomplete = candidates.find((el) => /\busername\b/.test(el.autocomplete || ""));
    if (byAutocomplete && isVisible(byAutocomplete)) {
      return byAutocomplete;
    }
    return candidates.find(
      (el) => ["text", "email", "tel", ""].includes(el.type) && !el.disabled && !el.readOnly && isVisible(el)
    );
  }

  function isVisible(el) {
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0 && getComputedStyle(el).visibility !== "hidden";
  }

  // Set the value the way a user would, so frameworks (React, Vue…) notice.
  function setValue(el, value) {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set;
    el.focus();
    setter.call(el, value);
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
  }

  // A password field may already be focused when we load.
  if (isPasswordField(deepActiveElement())) {
    showButton(deepActiveElement());
  }
})();
