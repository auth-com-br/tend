// The page's side of an agent driving tend-desktop's browser (core/browser.go,
// qml/Browser.qml): run in the page with runJavaScript, one call per request,
// answering synchronously with a plain object the window sends back as
// browser.reply. Waiting (for a page, for text) is the window's: it asks
// again on a timer, since runJavaScript does not wait for a promise.
//
// The snapshot follows Orca's shape (../orca/src/main/browser/
// snapshot-engine.ts): each element an agent can act on gets a ref, @e1,
// @e2…, kept in this page until the next snapshot. Orca walks Chromium's
// accessibility tree over CDP; QtWebEngine offers no CDP without opening a
// port, so this walks the DOM and names elements the way the tree would
// (aria-label, a <label>, the text, placeholder, title, alt).
//
// Events are dispatched from script, so a page can tell them from a person's
// (isTrusted is false); almost every page acts on them, and click() is the
// element's own.
(function () {
  if (window.__tendAgent) return;

  const refs = new Map();
  let next = 1;

  const ROLE_OF_TAG = { a: "link", button: "button", select: "combobox", textarea: "textbox", summary: "button", option: "option" };
  const INPUT_ROLE = {
    checkbox: "checkbox", radio: "radio", submit: "button", button: "button", reset: "button", image: "button",
    range: "slider", search: "searchbox", file: "button",
  };
  const ACTIONABLE_ROLES = new Set([
    "button", "link", "checkbox", "radio", "tab", "menuitem", "menuitemcheckbox", "menuitemradio", "option",
    "switch", "textbox", "searchbox", "combobox", "slider", "spinbutton", "treeitem", "listbox",
  ]);

  function role(el) {
    const aria = (el.getAttribute("role") || "").trim().split(/\s+/)[0];
    if (aria) return aria;
    const tag = el.tagName.toLowerCase();
    if (tag === "input") return INPUT_ROLE[(el.type || "text").toLowerCase()] || "textbox";
    if (tag === "a") return el.hasAttribute("href") ? "link" : "generic";
    if (el.isContentEditable) return "textbox";
    return ROLE_OF_TAG[tag] || "generic";
  }

  function clean(s, max) {
    s = String(s || "").replace(/\s+/g, " ").trim();
    return s.length > max ? s.slice(0, max - 1) + "…" : s;
  }

  function name(el) {
    const by = el.getAttribute("aria-labelledby");
    if (by) {
      const t = by.split(/\s+/).map((id) => document.getElementById(id)).filter(Boolean).map((e) => e.innerText).join(" ");
      if (t.trim()) return clean(t, 80);
    }
    const aria = el.getAttribute("aria-label");
    if (aria && aria.trim()) return clean(aria, 80);
    if (el.id) {
      const label = document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
      if (label && label.innerText.trim()) return clean(label.innerText, 80);
    }
    const wrap = el.closest("label");
    if (wrap && wrap !== el && wrap.innerText.trim()) return clean(wrap.innerText, 80);
    const tag = el.tagName.toLowerCase();
    if (tag === "input" && ["submit", "button", "reset"].includes((el.type || "").toLowerCase())) return clean(el.value, 80);
    if (tag === "img") return clean(el.alt, 80);
    const text = tag === "select" ? "" : el.innerText;
    if (text && text.trim()) return clean(text, 80);
    return clean(el.getAttribute("placeholder") || el.getAttribute("title") || el.getAttribute("alt") || "", 80);
  }

  function visible(el) {
    if (!el.isConnected) return false;
    const r = el.getBoundingClientRect();
    if (r.width <= 0 || r.height <= 0) return false;
    const st = getComputedStyle(el);
    return st.visibility !== "hidden" && st.display !== "none" && st.opacity !== "0";
  }

  function actionable(el) {
    const tag = el.tagName.toLowerCase();
    if (["a", "button", "select", "textarea", "summary"].includes(tag)) return tag !== "a" || el.hasAttribute("href");
    if (tag === "input") return (el.type || "").toLowerCase() !== "hidden";
    if (el.isContentEditable && (!el.parentElement || !el.parentElement.isContentEditable)) return true;
    if (ACTIONABLE_ROLES.has(role(el))) return true;
    if (el.hasAttribute("onclick")) return true;
    const ti = el.getAttribute("tabindex");
    if (ti !== null && Number(ti) >= 0) return true;
    // Styled <div>s that act as buttons (Orca's cursor-interactive pass): a
    // pointer cursor its parent does not have, with something to say.
    if (getComputedStyle(el).cursor === "pointer" && (!el.parentElement || getComputedStyle(el.parentElement).cursor !== "pointer")) {
      return Boolean(el.innerText && el.innerText.trim());
    }
    return false;
  }

  function describe(el) {
    const r = role(el);
    let line = `${r} "${name(el)}"`;
    const tag = el.tagName.toLowerCase();
    if (tag === "input" || tag === "textarea") {
      const type = (el.type || "").toLowerCase();
      if (type === "checkbox" || type === "radio") line += el.checked ? " checked" : " unchecked";
      else if (type === "password") line += el.value ? ' value="(hidden, filled)"' : ' value=""';
      else if (!["submit", "button", "reset", "image", "file"].includes(type)) line += ` value="${clean(el.value, 60)}"`;
    }
    if (tag === "select") {
      const opt = el.options[el.selectedIndex];
      line += ` value="${clean(opt ? opt.text : "", 60)}"`;
      const opts = Array.from(el.options).slice(0, 12).map((o) => clean(o.text, 30));
      line += ` options=[${opts.join(" | ")}${el.options.length > 12 ? " | …" : ""}]`;
    }
    if (tag === "a" && el.getAttribute("href")) {
      const href = el.getAttribute("href");
      if (!href.startsWith("javascript:")) line += ` href="${clean(href, 80)}"`;
    }
    if (el.disabled || el.getAttribute("aria-disabled") === "true") line += " disabled";
    if (el.getAttribute("aria-expanded")) line += el.getAttribute("aria-expanded") === "true" ? " expanded" : " collapsed";
    return line;
  }

  const MAX_ELEMENTS = 500;

  function snapshot() {
    refs.clear();
    next = 1;
    const lines = [`Page: ${document.title}`, `URL: ${location.href}`, ""];
    let count = 0;
    let cut = false;
    const walker = document.createTreeWalker(document.body || document.documentElement, NodeFilter.SHOW_ELEMENT);
    for (let el = walker.currentNode; el; el = walker.nextNode()) {
      if (!(el instanceof HTMLElement)) continue;
      const tag = el.tagName.toLowerCase();
      if (/^h[1-6]$/.test(tag) && visible(el)) {
        const t = clean(el.innerText, 120);
        if (t) lines.push(`${"#".repeat(Number(tag[1]))} ${t}`);
        continue;
      }
      if (!actionable(el) || !visible(el)) continue;
      if (count >= MAX_ELEMENTS) {
        cut = true;
        break;
      }
      const ref = `@e${next++}`;
      refs.set(ref, el);
      count++;
      lines.push(`[${ref}] ${describe(el)}`);
    }
    if (cut) lines.push(`… more than ${MAX_ELEMENTS} elements; scroll or use browser_read`);
    if (!count) lines.push("(nothing to act on is visible)");
    return { text: lines.join("\n"), elements: count, url: location.href, title: document.title };
  }

  function target(p) {
    if (p.ref) {
      const ref = p.ref.startsWith("@") ? p.ref : "@" + p.ref;
      const el = refs.get(ref);
      if (!el) throw new Error(`no element ${ref}: take a new browser_snapshot (refs last until the next one or a page change)`);
      if (!el.isConnected) throw new Error(`${ref} is no longer on the page: take a new browser_snapshot`);
      return el;
    }
    if (p.selector) {
      const el = document.querySelector(p.selector);
      if (!el) throw new Error(`nothing matches ${p.selector}`);
      return el;
    }
    throw new Error("give a ref (from browser_snapshot) or a selector");
  }

  function centre(el) {
    el.scrollIntoView({ block: "center", inline: "center", behavior: "instant" });
    const r = el.getBoundingClientRect();
    return { clientX: r.left + r.width / 2, clientY: r.top + r.height / 2 };
  }

  function mouse(el, type, at) {
    const init = Object.assign({ bubbles: true, cancelable: true, composed: true, view: window, button: 0 }, at);
    const E = type.startsWith("pointer") ? PointerEvent : MouseEvent;
    return el.dispatchEvent(new E(type, Object.assign(init, type.startsWith("pointer") ? { pointerType: "mouse", isPrimary: true } : {})));
  }

  function click(el) {
    const at = centre(el);
    // What is really under the point, as a person's click would reach it.
    const hit = document.elementFromPoint(at.clientX, at.clientY);
    const on = hit && (hit === el || el.contains(hit)) ? hit : el;
    for (const t of ["pointerover", "mouseover", "pointerdown", "mousedown"]) mouse(on, t, at);
    if (typeof on.focus === "function") on.focus({ preventScroll: true });
    for (const t of ["pointerup", "mouseup"]) mouse(on, t, at);
    on.click();
  }

  // The value setter of the element's own prototype: React and others watch
  // that, and ignore a value set on the instance.
  function setValue(el, value) {
    const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : el instanceof HTMLSelectElement ? HTMLSelectElement.prototype : HTMLInputElement.prototype;
    const setter = Object.getOwnPropertyDescriptor(proto, "value").set;
    setter.call(el, value);
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
  }

  function key(el, k, mods) {
    const init = Object.assign({ key: k, bubbles: true, cancelable: true, composed: true }, mods);
    if (k.length === 1) init.code = /[a-z]/i.test(k) ? "Key" + k.toUpperCase() : "";
    else init.code = k;
    const down = el.dispatchEvent(new KeyboardEvent("keydown", init));
    if (k.length === 1 || k === "Enter") el.dispatchEvent(new KeyboardEvent("keypress", init));
    el.dispatchEvent(new KeyboardEvent("keyup", init));
    return down;
  }

  function submitFrom(el) {
    const form = el.form || el.closest("form");
    if (form) {
      const btn = form.querySelector('button[type="submit"], input[type="submit"], button:not([type])');
      if (typeof form.requestSubmit === "function") form.requestSubmit(btn || undefined);
      else form.submit();
      return true;
    }
    return false;
  }

  function press(p) {
    const el = document.activeElement || document.body;
    const parts = String(p.key || "").split("+");
    const k = parts.pop();
    const mods = {
      ctrlKey: parts.includes("Control") || parts.includes("Ctrl"), shiftKey: parts.includes("Shift"),
      altKey: parts.includes("Alt"), metaKey: parts.includes("Meta"),
    };
    if (!k) throw new Error("give a key: Enter, Tab, Escape, ArrowDown, a letter, Control+a…");
    const goOn = key(el, k, mods);
    if (!goOn) return { pressed: p.key, prevented: true };
    const editable = el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement;
    if (k === "Enter" && !mods.ctrlKey && el instanceof HTMLInputElement) submitFrom(el);
    else if (k === "Tab") {
      const all = Array.from(document.querySelectorAll('a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"]), [contenteditable="true"]')).filter(visible);
      const i = all.indexOf(el);
      const to = all[(i + (mods.shiftKey ? -1 : 1) + all.length) % all.length];
      if (to) to.focus();
    } else if (editable && k === "Backspace") setValue(el, el.value.slice(0, -1));
    else if (editable && mods.ctrlKey && k.toLowerCase() === "a") el.select();
    else if (editable && k.length === 1 && !mods.ctrlKey && !mods.metaKey) setValue(el, el.value + k);
    return { pressed: p.key, focus: describe(document.activeElement || document.body) };
  }

  const ops = {
    snapshot,
    read(p) {
      const max = Number(p.max_chars) > 0 ? Number(p.max_chars) : 20000;
      let text = (document.body ? document.body.innerText : "").replace(/\n{3,}/g, "\n\n").trim();
      const cut = text.length > max;
      if (cut) text = text.slice(0, max) + `\n… (cut at ${max} characters of ${text.length})`;
      return { title: document.title, url: location.href, text };
    },
    click(p) {
      const el = target(p);
      const what = describe(el);
      click(el);
      return { clicked: what, url: location.href };
    },
    hover(p) {
      const el = target(p);
      const at = centre(el);
      for (const t of ["pointerover", "pointerenter", "mouseover", "mouseenter", "pointermove", "mousemove"]) mouse(el, t, at);
      return { hovered: describe(el) };
    },
    type(p) {
      const el = target(p);
      const text = String(p.text ?? "");
      centre(el);
      el.focus();
      if (el.isContentEditable) {
        if (!p.append) document.execCommand("selectAll", false);
        document.execCommand("insertText", false, text);
      } else if ("value" in el) {
        setValue(el, (p.append ? el.value : "") + text);
      } else {
        throw new Error(`${describe(el)} is not a field: click it, or type into an input`);
      }
      let submitted = false;
      if (p.submit) {
        if (key(el, "Enter", {})) submitted = submitFrom(el);
      }
      return { typed: describe(el), submitted, url: location.href };
    },
    select(p) {
      const el = target(p);
      if (!(el instanceof HTMLSelectElement)) throw new Error(`${describe(el)} is not a <select>: click it and choose the option`);
      const want = String(p.value ?? "");
      const opt = Array.from(el.options).find((o) => o.value === want) || Array.from(el.options).find((o) => o.text.trim() === want.trim());
      if (!opt) throw new Error(`no option "${want}" in ${describe(el)}`);
      setValue(el, opt.value);
      return { selected: opt.text, in: describe(el) };
    },
    press,
    scroll(p) {
      if (p.ref || p.selector) {
        const el = target(p);
        centre(el);
        return { scrolled_to: describe(el), y: Math.round(window.scrollY) };
      }
      const h = window.innerHeight * 0.8;
      switch (p.direction || "down") {
        case "up": window.scrollBy(0, -h); break;
        case "top": window.scrollTo(0, 0); break;
        case "bottom": window.scrollTo(0, document.documentElement.scrollHeight); break;
        default: window.scrollBy(0, h);
      }
      return { y: Math.round(window.scrollY), height: document.documentElement.scrollHeight, viewport: window.innerHeight };
    },
    // One look for browser_wait; the window asks again until found or late.
    check(p) {
      if (p.selector) return { found: Boolean(document.querySelector(p.selector)) };
      if (p.text) return { found: Boolean(document.body && document.body.innerText.includes(p.text)) };
      return { found: document.readyState === "complete" };
    },
  };

  window.__tendAgent = {
    run(op, p) {
      try {
        const f = ops[op];
        if (!f) return { error: `the page has no op ${op}` };
        return { result: f(p || {}) };
      } catch (e) {
        return { error: String(e && e.message ? e.message : e) };
      }
    },
  };
})();
