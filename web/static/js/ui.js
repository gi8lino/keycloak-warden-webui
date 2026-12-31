(() => {
  const content = document.getElementById("page-content");
  const skeleton = document.getElementById("page-loading");
  if (!content || !skeleton) return;

  const reset = () => {
    content.hidden = false;
    skeleton.hidden = true;
    document.querySelectorAll('button[aria-busy="true"]').forEach((button) => {
      button.removeAttribute("aria-busy");
      button.disabled = false;
    });
  };

  const show = () => {
    content.hidden = true;
    skeleton.hidden = false;
  };

  window.addEventListener("pageshow", reset);
  document.addEventListener("submit", (event) => {
    const form = event.target;
    if (event.defaultPrevented || !(form instanceof HTMLFormElement) || !form.checkValidity()) return;
    const button = event.submitter;
    if (button instanceof HTMLButtonElement) {
      button.setAttribute("aria-busy", "true");
      button.disabled = true;
    }
    form.closest("dialog")?.close();
    show();
  });
  document.addEventListener("click", (event) => {
    const link = event.target.closest?.("a[href]");
    if (!(link instanceof HTMLAnchorElement)) return;
    if (
      event.defaultPrevented ||
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.altKey ||
      event.shiftKey
    )
      return;
    if (
      link.origin !== location.origin ||
      link.target ||
      link.hasAttribute("download")
    )
      return;
    if (
      link.hash &&
      link.pathname === location.pathname &&
      link.search === location.search
    )
      return;
    show();
  });
})();

function setupSidebar() {
  const toggle = document.querySelector("#toggle-sidebar");
  const shell = document.querySelector(".shell");
  const setCollapsed = (collapsed) => {
    shell.classList.toggle("collapsed", collapsed);
    toggle.setAttribute("aria-expanded", String(!collapsed));
  };

  for (const link of document.querySelectorAll("aside nav a")) {
    link.title = link.textContent.trim();
  }
  toggle.hidden = false;
  toggle.addEventListener("click", () => {
    setCollapsed(!shell.classList.contains("collapsed"));
    try {
      localStorage.setItem(
        "warden.sidebar",
        toggle.getAttribute("aria-expanded"),
      );
    } catch {
      // Storage may be disabled in private browsing.
    }
  });
  try {
    setCollapsed(localStorage.getItem("warden.sidebar") === "false");
  } catch {
    setCollapsed(false);
  }
}

// Keep the forms reachable through ordinary fragment links without JavaScript.
function setupDialogForm(section) {
  const link = document.querySelector('a[href="#' + section.id + '"]');
  const dialog = document.createElement("dialog");
  dialog.setAttribute("aria-labelledby", section.querySelector("h2").id);
  const cancel = document.createElement("button");
  cancel.type = "button";
  cancel.textContent = "Cancel";
  cancel.className = "action";
  cancel.addEventListener("click", () => dialog.close());
  const submit = section.querySelector('button[type="submit"]');
  submit.before(cancel);
  section.replaceWith(dialog);
  dialog.append(section);
  link.addEventListener("click", (event) => {
    event.preventDefault();
    dialog.showModal();
  });
  if (location.hash === link.hash) dialog.showModal();
}

function setupQuickSearch(trigger) {
  const dialog = document.querySelector("#page-search");
  const input = dialog.querySelector("input");
  const results = dialog.querySelector("nav");
  const links = document.querySelectorAll(
    "aside > nav a, aside a[href$='/preferences']",
  );
  const filter = () => {
    const query = input.value.trim().toLowerCase();
    for (const link of results.children) {
      link.hidden = !link.textContent.toLowerCase().includes(query);
    }
    dialog.querySelector("p").hidden = Boolean(
      results.querySelector("a:not([hidden])"),
    );
  };
  const open = () => {
    input.value = "";
    results.replaceChildren(
      ...Array.from(links, (item) => {
        const link = item.cloneNode(true);
        link.removeAttribute("class");
        link.removeAttribute("aria-current");
        return link;
      }),
    );
    filter();
    dialog.showModal();
  };

  trigger.hidden = false;
  if (!navigator.platform.includes("Mac"))
    trigger.querySelector("kbd").textContent = "Ctrl K";
  trigger.addEventListener("click", open);
  dialog
    .querySelector("button")
    .addEventListener("click", () => dialog.close());
  dialog.addEventListener("close", () => results.replaceChildren());
  input.addEventListener("input", filter);
  input.addEventListener("keydown", (event) => {
    const first = results.querySelector("a:not([hidden])");
    if (event.key === "Enter") first?.click();
    if (event.key === "ArrowDown") first?.focus();
  });
  document.addEventListener("keydown", (event) => {
    if (!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== "k")
      return;
    if (
      !trigger.getClientRects().length ||
      document.querySelector("dialog[open]")
    )
      return;
    event.preventDefault();
    open();
  });
}

// Keep the inline disclosure available when the browser cannot open a modal.
function setupIncidentDialog(dialog) {
  if (!dialog.showModal) return;
  dialog
    .querySelector("button")
    .addEventListener("click", () => dialog.close());
  dialog.addEventListener("close", () => dialog.querySelector("dl")?.remove());
  for (const details of document.querySelectorAll(".incident-details")) {
    const fields = details.querySelector("dl");
    const trigger = document.createElement("button");
    trigger.type = "button";
    trigger.className = "incident-trigger icon-action";
    trigger.title = details.querySelector("summary").textContent;
    trigger.setAttribute("aria-label", trigger.title);
    trigger.append(
      document.getElementById("incident-icon").content.cloneNode(true),
    );
    trigger.setAttribute("aria-haspopup", "dialog");
    trigger.addEventListener("click", () => {
      dialog.append(fields);
      trigger.focus({ preventScroll: true });
      dialog.showModal();
    });

    details.replaceWith(trigger);
  }
}

// Keep links, disclosure controls and retry forms independent of row navigation.
function setupRow(row) {
  const link =
    row.querySelector("[data-review-link], .incident-trigger") ||
    row.querySelector('a[href*="/bans/"], a[href$="/attempts"]');
  if (!link) return;
  row.classList.add("clickable");
  row.addEventListener("click", (event) => {
    if (
      event.target.closest("a, details, button, form, input, label, select") ||
      window.getSelection()?.toString()
    )
      return;
    link.click();
  });
}

// Keep the clear button outside the label so it has its own accessible name.
function setupClearFilter(field) {
  const label = field.closest("label");
  const name =
    field.getAttribute("aria-label") || label.firstChild.textContent.trim();
  const wrapper = document.createElement("span");
  wrapper.className = "clearable";
  const target = label || field;
  target.replaceWith(wrapper);
  wrapper.append(target);

  const clear = document.createElement("button");
  clear.type = "button";
  clear.className = "clear-filter";
  clear.textContent = "×";
  clear.setAttribute(
    "aria-label",
    "Clear " + (name.startsWith("IP") ? name : name.toLowerCase()),
  );
  wrapper.append(clear);
  const update = () => {
    clear.hidden = !field.value;
  };
  field.addEventListener("input", update);
  field.addEventListener("change", update);
  window.addEventListener("pageshow", update);
  update();
  clear.addEventListener("click", () => {
    const applied =
      field.form && new URLSearchParams(location.search).get(field.name);
    field.value = "";
    field.dispatchEvent(new Event("input", { bubbles: true }));
    field.dispatchEvent(new Event("change", { bubbles: true }));
    field.focus();
    const autoSubmit =
      field.form?.hasAttribute("data-auto-apply") ||
      field.matches(".directory-filters select");
    if (applied && !autoSubmit) field.form.requestSubmit();
  });
}

setupSidebar();
document.querySelectorAll("#quick-search").forEach(setupQuickSearch);
document.querySelectorAll("#incident-dialog").forEach(setupIncidentDialog);
document.querySelectorAll("tbody tr").forEach(setupRow);
document.querySelectorAll(".dialog-form").forEach(setupDialogForm);

document
  .querySelectorAll(".filter-bar input, .filter-bar select")
  .forEach(setupClearFilter);
for (const form of document.querySelectorAll(".filter-bar")) {
  if (form.classList.contains("directory-filters")) {
    form.querySelector('button[type="submit"]').parentElement.hidden = true;
    form.addEventListener("change", (event) => {
      if (event.target.matches("select")) form.requestSubmit();
    });
  }
  if (form.hasAttribute("data-auto-apply")) {
    form.querySelector('button[type="submit"]').parentElement.hidden = true;
    form.addEventListener("change", () => form.requestSubmit());
  }
  form.addEventListener("formdata", ({ formData }) => {
    for (const [name, value] of [...formData])
      if (!value) formData.delete(name);
  });
}

// Render outside scrolling tables so the last column cannot clip its tooltip.
function setupActionHints() {
  const hint = document.createElement("div");
  hint.className = "action-hint";
  hint.setAttribute("role", "tooltip");
  hint.hidden = true;
  document.body.append(hint);
  const hide = () => {
    hint.hidden = true;
  };
  for (const control of document.querySelectorAll(
    ".clear-filter, .icon-action, .refresh-link, td a[aria-label]",
  )) {
    const label = control.getAttribute("aria-label");
    if (!label) continue;
    control.removeAttribute("title");
    const show = () => {
      const rect = control.getBoundingClientRect();
      const gap = 8;
      hint.textContent = label;
      hint.hidden = false;
      const left = rect.left + (rect.width - hint.offsetWidth) / 2;
      hint.style.left =
        Math.max(gap, Math.min(left, innerWidth - hint.offsetWidth - gap)) +
        "px";
      const above = rect.top - hint.offsetHeight - gap;
      hint.style.top = (above < gap ? rect.bottom + gap : above) + "px";
    };
    control.addEventListener("pointerenter", show);
    control.addEventListener("focus", show);
    for (const event of ["pointerleave", "blur", "click"])
      control.addEventListener(event, hide);
  }
  window.addEventListener("scroll", hide, true);
  window.addEventListener("resize", hide);
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") hide();
  });
}

setupActionHints();

// Filter only the events on the current history page.
function bindHistory(article, state) {
  const find = (selector) => article.querySelector(selector);
  const filter = find("[data-history-filter]");
  const revisions = find("#delivery-history");
  const events = find("[data-events]");

  function filterHistory(kind) {
    state.kind = kind;
    const name = filter?.value;
    for (const button of article.querySelectorAll("[data-kind]"))
      button.setAttribute("aria-pressed", button.dataset.kind === kind);
    if (revisions) {
      events.hidden = kind === "revisions";
      revisions.hidden = !events.hidden;
      for (const row of revisions.querySelectorAll("[data-history-target]"))
        row.hidden = !!name && row.dataset.historyTarget !== name;
      for (const group of revisions.querySelectorAll("[data-revision]"))
        group.hidden = !group.querySelector("[data-history-target]:not([hidden])");
      find("[data-empty-revisions]").hidden = !!find("[data-revision]:not([hidden])");
    }
    for (const entry of article.querySelectorAll("[data-category]")) {
      const names = [...entry.querySelectorAll("[data-target]")];
      entry.hidden = (kind !== "all" && entry.dataset.category !== kind) ||
        (!!name && !names.some((node) => node.textContent === name));
    }
    for (const day of article.querySelectorAll("[data-day]"))
      day.hidden = !day.querySelector("[data-category]:not([hidden])");
    find("[data-empty]").hidden = !!find("[data-day]:not([hidden])");
  }

  if (filter) {
    const names = new Set();
    for (const span of article.querySelectorAll("[data-target]"))
      names.add(span.textContent);
    for (const row of article.querySelectorAll("[data-history-target]"))
      names.add(row.dataset.historyTarget);
    for (const link of document.querySelectorAll("[data-show-history]")) {
      names.add(link.dataset.showHistory);
      link.onclick = () => {
        filter.value = link.dataset.showHistory;
        filterHistory("revisions");
      };
    }
    for (const name of [...names].sort()) filter.add(new Option(name, name));
    filter.hidden = false;
    filter.onchange = () => filterHistory(state.kind);
    if (location.hash === "#delivery-history" || article.hasAttribute("data-revisions-first"))
      state.kind = "revisions";
  }

  for (const button of article.querySelectorAll("[data-kind]"))
    button.onclick = () => filterHistory(button.dataset.kind);

  filterHistory(state.kind);
}

for (const history of document.querySelectorAll(".event-history")) {
  if (!history.closest("[data-review]")) bindHistory(history, { kind: "all" });
}

// Apply the same controls to direct review links and fetched dialog content.
function bindReview(article, state) {
  const find = (selector) => article.querySelector(selector);
  const action = find("[data-action]");
  const manage = find("[data-manage]");
  const browse = find("[data-browse]");

  function selectTab(tab) {
    state.tab = tab;
    for (const button of article.querySelectorAll("[data-tab]"))
      button.setAttribute("aria-pressed", button.dataset.tab === tab);
    for (const section of article.querySelectorAll("[data-section]"))
      section.hidden = section.dataset.section !== tab;
  }

  for (const button of article.querySelectorAll("[data-tab]"))
    button.onclick = () => selectTab(button.dataset.tab);
  selectTab(state.tab);
  bindHistory(find(".event-history"), state);
  if (!action) return;

  manage.onclick = () => {
    action.hidden = false;
    browse.hidden = true;
    manage.hidden = true;
    action.querySelector("input:not([type=hidden]), button").focus();
  };
  find("[data-cancel]").onclick = () => {
    action.reset();
    action.onchange();
    action.hidden = true;
    browse.hidden = false;
    manage.hidden = false;
    find("[data-feedback]").textContent = "";
    manage.focus();
  };
  action.onchange = () => {
    const targets = find("[data-targets]");
    if (targets) targets.disabled = action.elements.scope?.value === "all";
  };
}

for (const article of document.querySelectorAll("[data-review]")) {
  bindReview(article, {
    tab: Number(article.dataset.page) > 1 ? "history" : "overview",
    kind: "all",
  });
}

// Keep the directory mounted so closing a review restores the original row.
function setupReview(dialog) {
  const links = [...document.querySelectorAll("[data-review-link]")];
  const panel = dialog.querySelector("[data-panel]");
  const navigation = dialog.querySelector("header");
  const prev = dialog.querySelector("[data-prev]");
  const next = dialog.querySelector("[data-next]");
  let index = 0;
  let request;

  const state = { tab: "overview", kind: "all" };
  let saving = false;
  let changed = false;

  async function load(url, message = "") {
    request?.abort();
    request = new AbortController();
    const { signal } = request;
    dialog.scrollTop = 0;
    dialog.prepend(navigation);
    panel.textContent = "Loading…";
    try {
      const response = await fetch(url, { signal, mode: "same-origin" });
      if (!response.ok || response.redirected) throw new Error();
      const doc = new DOMParser().parseFromString(
        await response.text(),
        "text/html",
      );
      const article = doc.querySelector("[data-review]");
      if (!article) throw new Error();
      if (signal.aborted) return;
      panel.replaceChildren(article);
      article.querySelector(".review-heading").append(navigation);
      bindReview(article, state);
      article.querySelector("[data-feedback]").textContent = message;
    } catch {
      if (signal.aborted) return;
      const retry = document.createElement("button");
      retry.type = "button";
      retry.textContent = "Try again";
      retry.onclick = () => load(url);
      panel.replaceChildren("Could not load this record. ", retry);
    }
  }

  function open(n) {
    if (!links[n]) return;
    index = n;
    prev.disabled = n === 0;
    next.disabled = n === links.length - 1;
    dialog.querySelector("[data-position]").textContent =
      n + 1 + " of " + links.length;
    if (!dialog.open) {
      links[n].focus({ preventScroll: true });
      dialog.showModal();
    }
    load(links[n].href);
  }

  links.forEach((link, n) => {
    link.setAttribute("aria-haspopup", "dialog");
    link.addEventListener("click", (event) => {
      if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey)
        return;
      event.preventDefault();
      open(n);
    });
  });
  dialog.addEventListener("click", (event) => {
    const link = event.target.closest(".pagination a");
    if (!link) return;
    event.preventDefault();
    if (!saving) load(link.href);
  });
  dialog.addEventListener("submit", async (event) => {
    event.preventDefault();
    const form = event.target;
    const feedback = panel.querySelector("[data-feedback]");
    const body = new URLSearchParams(new FormData(form));
    if (
      form.hasAttribute("data-action") &&
      body.get("scope") !== "all" &&
      !body.has("destinations")
    ) {
      feedback.textContent = "Select at least one enforcement destination.";
      return;
    }
    if (saving) return;
    saving = true;
    const inputs = [...dialog.querySelectorAll("button:enabled, input:enabled")];
    for (const control of inputs) control.disabled = true;
    feedback.textContent = "Saving…";
    try {
      const response = await fetch(form.action, {
        method: "POST",
        mode: "same-origin",
        redirect: "error",
        headers: { "X-Warden-Review": "1" },
        body,
      });
      if (response.status !== 204) {
        const doc = new DOMParser().parseFromString(await response.text(), "text/html");
        feedback.textContent = doc.querySelector('[role="alert"] p')?.textContent ||
          "Could not save. Review the current state and try again.";
        return;
      }
      changed = true;
      state.kind = "all";
      await load(links[index].href, form.action.endsWith("/retry") ? "Retry queued." : "Ban updated.");
    } catch {
      feedback.textContent = "Could not confirm the change. Refresh before trying again.";
    } finally {
      saving = false;
      for (const control of inputs) control.disabled = false;
    }
  });
  dialog.oncancel = (event) => {
    if (saving) event.preventDefault();
    const cancel = panel.querySelector("[data-action]:not([hidden]) [data-cancel]");
    if (!saving && cancel) {
      event.preventDefault();
      cancel.click();
    }
  };
  prev.onclick = () => open(index - 1);
  next.onclick = () => open(index + 1);
  dialog.querySelector("[data-close]").onclick = () => dialog.close();
  dialog.addEventListener("close", () => {
    request?.abort();
    state.tab = "overview";
    state.kind = "all";
    if (changed) location.reload();
  });
  dialog.addEventListener("keydown", (event) => {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    if (saving || panel.querySelector("[data-action]:not([hidden])")) return;
    if (event.key === "ArrowLeft") open(index - 1);
    if (event.key === "ArrowRight") open(index + 1);
  });
}

document.querySelectorAll("#review-modal").forEach(setupReview);

// Keep the exact server time available while displaying the remaining lifetime.
function updateExpiry() {
  for (const time of document.querySelectorAll("[data-expiry]")) {
    const minutes = Math.ceil(
      (Number(time.dataset.expiry) - Date.now()) / 60000,
    );
    if (minutes <= 0) time.textContent = "Due";
    else if (minutes < 60) time.textContent = minutes + " min";
    else
      time.textContent =
        Math.floor(minutes / 60) + " h " + (minutes % 60) + " min";
  }
}

if (document.querySelector("[data-expiry]")) {
  updateExpiry();
  setInterval(updateExpiry, 30000);
}

// Preserve the clicked task's form action when confirming a manual run.
function setupMaintenance(form) {
  const dialog = document.querySelector("#confirm-task");
  if (!dialog?.showModal) return;
  const run = dialog.querySelector("[data-run]");
  dialog.querySelector("[data-cancel]").onclick = () => dialog.close();
  for (const button of form.querySelectorAll("button[formaction]")) {
    button.onclick = (event) => {
      event.preventDefault();
      const prune = button.getAttribute("formaction").endsWith("/prune");
      dialog.querySelector("#task-question").textContent =
        button.getAttribute("aria-label") + "?";
      dialog.querySelector("[data-prune]").hidden = !prune;
      dialog.querySelector("[data-optimize]").hidden = prune;
      run.onclick = () => {
        dialog.close();
        form.requestSubmit(button);
      };
      dialog.showModal();
    };
  }
}

document.querySelectorAll("#maintenance-tasks").forEach(setupMaintenance);
