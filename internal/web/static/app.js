// The script of the web interface. It holds no rule about issues or agents.
(() => {
  "use strict";

  const answers = {
    401: "This browser is not logged in any more. Open the current address of taskmgr-ui.",
    403: "taskmgr-ui refused the request. Open the address that it printed.",
    404: "taskmgr-ui does not know this address.",
    409: "This page shows a store that is not open now, or taskmgr-ui was started again. Load the page again.",
    413: "The text is too long for taskmgr-ui.",
  };

  const clearLine = () => document.getElementById("line").replaceChildren();

  // The server keeps the notices. This line is for what it cannot report.
  const show = (text, success = false) => {
    const line = document.createElement("div");
    line.className = "notice";
    const words = document.createElement("p");
    words.textContent = text;
    const dismiss = document.createElement("button");
    dismiss.type = "button";
    dismiss.textContent = "Dismiss";
    dismiss.addEventListener("click", clearLine);
    line.append(words, dismiss);
    document.getElementById("line").replaceChildren(line);
    if (success) {
      line.dataset.success = "";
      setTimeout(() => line.remove(), 5000);
    }
  };

  // htmx swaps no error but a 422, so the page keeps its rows and its typed
  // text (the htmx-config of layout.html). An error with no text has a notice.
  document.addEventListener("htmx:response:error", (event) => {
    const { response, text } = event.detail.ctx;
    if (!text) return;
    if (response.status >= 500) {
      show(text);
    } else if (response.status !== 422) {
      show(answers[response.status] ?? `taskmgr-ui did not accept the request (${response.status}).`);
    }
  });

  document.addEventListener("htmx:error", () => {
    show("No connection to taskmgr-ui.");
  });

  // A search in the head draws main and Back draws body, the region with them.
  const drawnBy = (target) => (target.matches("main, body") ? "region" : target.id);

  // htmx reports a swap for a refused request too, of nothing.
  document.addEventListener("htmx:after:swap", (event) => {
    const { target, response } = event.detail.ctx;
    if (target && drawnBy(target) === "region" && response.status < 400) clearLine();
  });

  // The tab keeps the address and the scroll position of the list it showed
  // last. The back link of an issue leads there, also after a chain of issues.
  const kept = JSON.parse(sessionStorage.getItem("list"));
  const linkBack = () => {
    const back = document.querySelector("[data-back]");
    if (!back || !kept) {
      return;
    }
    back.href = kept.address;
    back.onclick = (event) => {
      if (!event.ctrlKey && !event.metaKey && !event.shiftKey) {
        sessionStorage.setItem("back", kept.address);
      }
    };
  };
  linkBack();
  // Back from a search in the head draws the issue page again.
  document.addEventListener("htmx:after:swap", linkBack);
  if (document.querySelector("[data-list]")) {
    if (sessionStorage.getItem("back") === location.pathname + location.search) {
      scrollTo(0, kept.scroll);
    }
    sessionStorage.removeItem("back");
  }
  // A search in the head makes any page a list.
  addEventListener("pagehide", () => {
    if (document.querySelector("[data-list]")) {
      sessionStorage.setItem("list", JSON.stringify({ address: location.pathname + location.search, scroll: scrollY }));
    }
  });

  const page = document.documentElement.dataset;
  let since = page.since;
  let following = true;
  let stream = null;
  let retry = 0;
  let lost = 0;

  // A region names its topics in data-topics, and its address in data-url when
  // that is not the one of the page. It is read again 100 ms after a change,
  // and never while another request for it runs: that one can be of an older
  // filter, or from before the change.
  const regions = new Map();
  const stateOf = (id) => {
    if (!regions.has(id)) regions.set(id, { requests: 0, due: false, timer: 0 });
    return regions.get(id);
  };

  // The region stays as it is while a card is dragged, its menu is open or the
  // menu of a selected text is: a refresh waits, and so does an answer that is on
  // its way.
  let dragged = null;
  const openMenu = () => document.querySelector("#region :popover-open");
  let whenFree = Promise.withResolvers();
  const isHeld = () => dragged !== null || openMenu() !== null || selectionMenu().matches(":popover-open");
  const letGo = () => {
    if (isHeld()) return;
    whenFree.resolve();
    whenFree = Promise.withResolvers();
    if (stateOf("region").due) refresh("region");
  };
  document.addEventListener("htmx:before:request", (event) => {
    const { ctx } = event.detail;
    if (drawnBy(ctx.target) !== "region") return;
    const send = ctx.fetch;
    ctx.fetch = async (...request) => {
      const answer = await send(...request);
      const read = answer.text.bind(answer);
      answer.text = async () => {
        const text = await read();
        // The wait is no part of the time that htmx gives the server.
        clearTimeout(ctx.requestTimeout);
        while (isHeld()) await whenFree.promise;
        ctx.request.signal.throwIfAborted();
        return text;
      };
      return answer;
    };
  });

  // A drop is a click on "Move to" in the menu of the card, so both send one
  // request. The column of the card itself is off there.
  const columnAt = ({ target }) => {
    const column = dragged && target.closest?.(".board > section");
    return column && !column.contains(dragged) ? column : null;
  };
  const markColumn = (column) => {
    for (const section of document.querySelectorAll(".board > section")) section.classList.toggle("over", section === column);
  };
  document.addEventListener("dragstart", (event) => {
    if (!event.target.matches?.(".card")) return;
    dragged = event.target;
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", dragged.dataset.id);
    // A browser ends a drag when the page changes under its start.
    setTimeout(() => {
      dragged?.classList.add("dragged");
      dragged?.closest(".board").classList.add("dragging");
    });
  });
  document.addEventListener("dragover", (event) => {
    const column = columnAt(event);
    if (dragged) markColumn(column);
    if (column) event.preventDefault();
  });
  document.addEventListener("drop", (event) => {
    const column = columnAt(event);
    if (!column) return;
    event.preventDefault();
    dragged.querySelector(`[data-column="${column.id}"]`).click();
  });
  document.addEventListener("dragend", () => {
    if (!dragged) return;
    markColumn(null);
    dragged.closest(".board").classList.remove("dragging");
    dragged.classList.remove("dragged");
    dragged = null;
    letGo();
  });

  // A busy store can hold a move for some seconds. The card of the issue says so
  // until the last answer, also when a filter took it away and brings a new one.
  const moves = new Map();
  const markMovedCards = () => {
    const moved = new Set(moves.values());
    for (const card of document.querySelectorAll(".board .card")) card.ariaBusy = moved.has(card.dataset.id) ? "true" : null;
  };
  document.addEventListener("htmx:before:request", ({ detail: { ctx } }) => {
    if (!ctx.sourceElement.matches("[data-column]")) return;
    moves.set(ctx, ctx.sourceElement.closest(".card").dataset.id);
    markMovedCards();
  });
  document.addEventListener("htmx:after:swap", markMovedCards);
  document.addEventListener("htmx:finally:request", ({ detail: { ctx } }) => {
    if (moves.delete(ctx)) markMovedCards();
  });

  // The menu closes when the focus leaves it, so it cannot hold the region
  // while the operator types a filter.
  document.addEventListener("toggle", letGo, true);
  document.addEventListener("focusin", ({ target }) => {
    const menu = openMenu();
    if (menu && !menu.contains(target) && !menu.parentElement.contains(target)) menu.hidePopover();
  });
  document.addEventListener("click", async ({ target }) => {
    if (target.dataset?.does !== "issue.copy-id") return;
    const id = target.dataset.copy;
    try {
      await navigator.clipboard.writeText(id);
      show(`Copied ${id}`, true);
    } catch {
      show(`The browser did not copy ${id}.`);
    }
  });

  const refresh = (id) => {
    const state = stateOf(id);
    state.due = true;
    state.timer ||= setTimeout(() => {
      state.timer = 0;
      const region = document.getElementById(id);
      if (!region || !following || state.requests > 0 || (id === "region" && isHeld())) return;
      state.due = false;
      if ("whole" in region.dataset) {
        location.reload();
        return;
      }
      htmx.ajax("GET", region.dataset.url ?? location.pathname + location.search, {
        source: region,
        target: region,
        swap: "outerMorph",
      });
    }, 100);
  };

  document.addEventListener("htmx:before:request", (event) => {
    stateOf(drawnBy(event.detail.ctx.target)).requests++;
  });
  document.addEventListener("htmx:finally:request", (event) => {
    const { target, response } = event.detail.ctx;
    // After a Back that failed, the page is not the one of the address.
    if (target === document.body && !(response?.status < 400)) {
      document.getElementById("region")?.setAttribute("data-whole", "");
    }
    const id = drawnBy(target);
    const state = stateOf(id);
    state.requests = Math.max(0, state.requests - 1);
    if (state.due) refresh(id);
  });

  // A page with changed text stays when its store number is an old one. The
  // filter is no such text: loadAgain takes it along in the address.
  // A form that the server refused holds the typed text as its own.
  const changedForms = () =>
    [...document.querySelectorAll("form:not([role=search], #chat-form)")].filter((form) =>
      "changed" in form.dataset || [...form.querySelectorAll("input, textarea, option")].some((field) =>
        field.matches("option")
          ? field.selected !== field.defaultSelected
          : field.value !== field.defaultValue || field.checked !== field.defaultChecked));
  const hasChangedText = () => changedForms().length > 0;

  // The browser asks before it leaves a changed form. The tab keeps the text of
  // a new comment instead, for each issue of each store.
  let saved = false;
  const isChanged = () => changedForms().some((form) => !("draft" in form.dataset));
  addEventListener("beforeunload", (event) => {
    if (!saved && isChanged()) event.preventDefault();
  });
  // A search in the head draws over the form and leaves no page. With a changed
  // form it waits for Enter, and then opens its page, so the browser asks.
  document.addEventListener("htmx:before:request", (event) => {
    const { target, sourceEvent } = event.detail.ctx;
    if (!target.matches("main") || !isChanged()) return;
    event.preventDefault();
    if (sourceEvent.type === "submit") location.assign(`/search?${new URLSearchParams(new FormData(sourceEvent.target))}`);
  });

  const newComment = () => document.querySelector("[data-draft] textarea");
  const draftKey = () => `draft ${page.storeName} ${newComment().form.getAttribute("hx-post")}`;
  const showDraft = () => {
    if (newComment()) newComment().value = sessionStorage.getItem(draftKey()) ?? newComment().value;
  };
  showDraft();
  // Back from a search in the head draws the field again.
  document.addEventListener("htmx:after:swap", (event) => {
    if (event.detail.ctx.target.matches("main, body")) showDraft();
  });
  document.addEventListener("input", (event) => {
    if (event.target.closest("[data-draft]")) sessionStorage.setItem(draftKey(), event.target.value);
  });

  // A refusal leaves its reason and the typed text in the form.
  const emptyDraft = () => {
    const field = newComment();
    sessionStorage.removeItem(draftKey());
    field.closest("form").querySelector(".refusal")?.remove();
    field.defaultValue = "";
    field.value = "";
  };

  // The tab also keeps the text that it sent until the answer comes. A page left
  // before that does not get the answer, so the next one looks for the text in
  // the comments. A send that still runs on this page has its answer to come.
  const sentKey = () => `sent ${draftKey()}`;
  const dropSentDraft = () => {
    const field = newComment();
    if (!field || field.matches(":disabled")) return;
    const text = sessionStorage.getItem(sentKey());
    if (text === null) return;
    if (![...document.querySelectorAll(".comment")].some(({ dataset }) => dataset.text === text.trim())) return;
    sessionStorage.removeItem(sentKey());
    if (field.value === text) emptyDraft();
  };
  dropSentDraft();
  document.addEventListener("htmx:after:swap", dropSentDraft);
  document.addEventListener("htmx:before:request", (event) => {
    if (event.detail.ctx.sourceElement.matches("[data-draft]")) sessionStorage.setItem(sentKey(), newComment().value);
  });

  // A dialog with changed text asks before it closes, as the browser does for a
  // form page.
  const mayClose = (dialog) =>
    !changedForms().some((form) => dialog.contains(form)) || confirm("Close without saving? The changed text is lost.");
  document.addEventListener("submit", (event) => {
    if (event.target.id === "dialog-cancel" && !mayClose(event.target.closest("dialog"))) event.preventDefault();
  });

  document.addEventListener("keydown", (event) => {
    const dialog = event.key === "Escape" && document.querySelector("dialog[open]");
    // A refusal needs the dialog that sent the form.
    if (dialog && (dialog.querySelector("fieldset:disabled") || !mayClose(dialog))) event.preventDefault();
    if (event.key === "Enter" && (event.ctrlKey || event.metaKey) && event.target.matches("input, select, textarea")) {
      event.preventDefault();
      event.target.form?.requestSubmit();
    }
  });

  document.addEventListener("htmx:after:request", (event) => {
    const { sourceElement, response, hx } = event.detail.ctx;
    if (hx.redirect) saved = true;
    if (sourceElement.matches("[data-draft]")) sessionStorage.removeItem(sentKey());
    if (response.status !== 204 || !sourceElement.matches("form")) return;
    if ("draft" in sourceElement.dataset) emptyDraft();
    sourceElement.closest("dialog")?.close();
  });

  // A saved comment takes the focus with it: its field was off during the
  // request, and the button that opened its dialog goes with the refresh.
  document.addEventListener("htmx:finally:request", (event) => {
    const { sourceElement, response } = event.detail.ctx;
    if (response?.status !== 204 || !sourceElement.matches("[data-draft], #comment-edit, #comment-delete")) return;
    // htmx turns the field on again after this event.
    setTimeout(() => {
      if (document.activeElement === document.body || !sourceElement.matches("[data-draft]")) newComment()?.focus();
    });
  });

  // The head and the foot of a page are the parts that stay at the two ends of
  // the window. The notices stand over the foot, and the focus stays between
  // the head and the notices, whatever their heights.
  const edgeNames = ["head", "foot", "notices"];
  const edges = new ResizeObserver((entries) => {
    for (const { target } of entries) {
      const name = edgeNames.find((edge) => edge in target.dataset);
      if (target.isConnected) document.documentElement.style.setProperty(`--${name}`, `${target.offsetHeight}px`);
    }
  });
  const followEdges = () => {
    edges.disconnect();
    for (const name of edgeNames) {
      const edge = document.querySelector(`[data-${name}]`);
      if (edge) edges.observe(edge);
      else document.documentElement.style.removeProperty(`--${name}`);
    }
  };
  followEdges();
  document.addEventListener("htmx:after:swap", followEdges);

  // On a narrow window the agent panel begins where the head ends, or the bar
  // of a lost server, and at the top when the page is scrolled past both.
  const placePanel = () => {
    const ends = [...document.querySelectorAll(".bar, .lost")].map((part) => part.getBoundingClientRect().bottom);
    document.documentElement.style.setProperty("--bar", `${Math.max(0, ...ends)}px`);
  };
  const bars = new ResizeObserver(placePanel);
  const followBars = () => {
    for (const part of document.querySelectorAll(".bar, .lost")) bars.observe(part);
  };
  followBars();
  document.addEventListener("htmx:after:swap", followBars);
  addEventListener("scroll", placePanel);

  // A dialog comes from the server when it is asked for, and goes when it
  // closes.
  document.addEventListener("htmx:after:swap", (event) => {
    if (event.detail.ctx.target.id === "dialog") event.detail.ctx.target.querySelector("dialog")?.showModal();
  });
  document.addEventListener("close", (event) => event.target.remove(), true);

  // The agent panel stands beside every page. The tab keeps the number of its
  // chat, the removed chips, the switch and the unsent text, so they survive a
  // change of page. The server keeps the rest.
  const panel = () => document.getElementById("agent");
  const chatForm = () => document.getElementById("chat-form");
  const chatKey = `chat ${page.storeName}`;
  const chat = { number: "", open: false, dropped: [], mayChange: false, text: "", sent: "", taken: null, ...JSON.parse(sessionStorage.getItem(chatKey)) };
  const keepChat = () => sessionStorage.setItem(chatKey, JSON.stringify(chat));
  const promptTurns = () => [...panel().querySelectorAll("[data-role=you]")].map(({ dataset }) => dataset);
  const prompts = () => promptTurns().map(({ text }) => text);

  const setPrompt = (text) => {
    const field = chatForm().elements.prompt;
    field.value = text;
    chat.text = text;
    keepChat();
    field.focus();
    field.setSelectionRange(text.length, text.length);
  };

  let turns = 0;
  const showLastTurn = () => {
    const log = panel().querySelector(".turns");
    if (!log || log.children.length === turns) return;
    turns = log.children.length;
    log.scrollTop = log.scrollHeight;
  };

  // The server took the sent text as the prompt with this mark. The text comes
  // back into an empty field when the transcript says that the agent did not get
  // that prompt.
  const takeText = (prompt) => {
    if (!chat.sent) return;
    if (chat.text === chat.sent) chat.text = "";
    chat.taken = { prompt, text: chat.sent };
    chat.sent = "";
  };
  const returnRefused = () => {
    if (!promptTurns().some((turn) => "refused" in turn && turn.prompt === chat.taken?.prompt)) return;
    chat.text ||= chat.taken.text;
    chat.taken = null;
    keepChat();
    chatForm().elements.prompt.value = chat.text;
  };

  const drawChat = () => {
    const { chat: number, since: read } = panel().querySelector("[data-chat]").dataset;
    const form = chatForm();
    if (number !== chat.number) Object.assign(chat, { number, dropped: [], mayChange: form?.elements["may-change"].value === "1" });
    chat.open = true;
    // A page left before the answer does not know that the server took the text.
    const last = promptTurns().at(-1);
    if (last?.text === chat.sent.trim().split(/\s*\n\s*/).join(" ")) takeText(last.prompt);
    chat.sent = "";
    keepChat();
    if (form) {
      form.elements["may-change"].value = chat.mayChange ? "1" : "";
      form.elements.prompt.value = chat.text;
    }
    returnRefused();
    turns = 0;
    showLastTurn();
    followChat();
    // The stream told of a change while the panel was read, and no transcript
    // was there to read it.
    if (read !== since) refresh("transcript");
  };
  const loadChat = () => {
    if (chat.open) htmx.ajax("GET", `/chats/${chat.number || "none"}`, { source: panel(), target: panel(), swap: "innerHTML" });
  };
  const hideChat = () => {
    chat.open = false;
    keepChat();
    panel().replaceChildren();
    followChat();
    document.getElementById("agent-button").focus();
  };

  // The server learns from each request which page and which chat the tab shows,
  // and which chips of it are removed.
  document.addEventListener("htmx:config:request", (event) => {
    const { sourceElement: source, request: { action, body } } = event.detail.ctx;
    if (!action.startsWith("/chats")) return;
    // htmx leaves out the value of a button in a form that does not send it.
    if (source.matches("button[name]")) body.set(source.name, source.value);
    body.set("page", location.pathname + location.search);
    if (chat.number) body.set("chat", chat.number);
    for (const key of chat.dropped) body.append("dropped", key);
    if (chat.open) body.set("open", "1");
  });
  document.addEventListener("htmx:before:request", (event) => {
    if (!/^\/chats\/[^/]+\/(send|terminal)$/.test(event.detail.ctx.request.action)) return;
    chat.sent = chat.text;
    keepChat();
  });
  document.addEventListener("htmx:after:swap", (event) => {
    const { target, request, response } = event.detail.ctx;
    if (!target || response.status >= 400) return;
    if (target.id === "agent") {
      drawChat();
      if (request.method === "POST") chatForm()?.elements.prompt.focus();
    }
    if (target.id === "transcript") {
      returnRefused();
      showLastTurn();
    }
    if (target === document.body) loadChat();
  });
  document.addEventListener("chat-taken", ({ detail }) => {
    const field = chatForm()?.elements.prompt;
    takeText(detail.prompt);
    keepChat();
    if (field) field.value = chat.text;
    returnRefused();
  });
  document.addEventListener("chat-hidden", hideChat);
  // The panel offers the issue of the page.
  for (const change of ["htmx:after:history:push", "htmx:after:history:replace"]) {
    document.addEventListener(change, () => { if (chat.open) refresh("transcript"); });
  }

  document.addEventListener("input", ({ target }) => {
    if (target.form !== chatForm() || !target.form) return;
    if (target.name === "prompt") chat.text = target.value;
    else chat.mayChange = target.value === "1";
    keepChat();
  });
  document.addEventListener("click", ({ target }) => {
    const { does, intent } = target.dataset;
    if (intent) setPrompt(`${intent} ${chat.text.replace(/^\/\S*\s*/, "")}`);
    if (does === "conversation.hide") hideChat();
    if (does === "conversation.recall-prompt") setPrompt(target.closest("[data-text]").dataset.text);
    if (does === "conversation.drop-chip") {
      const chip = target.closest("[data-chip]");
      chat.dropped.push(chip.dataset.chip);
      keepChat();
      chip.remove();
      refresh("transcript");
      chatForm().elements.prompt.focus();
    }
  });
  // Up in an empty field recalls the last prompt, and again an earlier one.
  let recalled = 0;
  document.addEventListener("keydown", (event) => {
    const { key, target } = event;
    if (!chatForm() || target !== chatForm().elements.prompt || event.isComposing) return;
    if (key === "Enter" && !event.shiftKey && !event.ctrlKey && !event.metaKey) {
      event.preventDefault();
      chatForm().requestSubmit();
    }
    if (key !== "ArrowUp" && key !== "ArrowDown") return;
    const sent = [...prompts(), ""];
    if (target.value === "") recalled = sent.length - 1;
    const next = recalled + (key === "ArrowUp" ? -1 : 1);
    if (target.value !== sent[recalled] || sent[next] === undefined) return;
    event.preventDefault();
    recalled = next;
    setPrompt(sent[next]);
  });

  // A selected text opens a menu. Each entry works on the text of the moment the
  // menu opened, so a refresh cannot change it.
  const selectionMenu = () => document.getElementById("selection-menu");
  let selected = { text: "", comments: "" };
  const closeSelectionMenu = () => {
    if (selectionMenu().matches(":popover-open")) selectionMenu().hidePopover();
  };
  const openSelectionMenu = () => {
    const selection = getSelection();
    const text = selection.toString();
    if (!text.trim() || !selection.rangeCount) return;
    const range = selection.getRangeAt(0);
    const node = range.commonAncestorContainer;
    const area = (node.closest ? node : node.parentElement).closest(".markdown, .turns, .preview, .pane, .issue .text");
    if (!area) return;
    selected = { text, comments: area.closest("[data-comments]")?.dataset.comments ?? "" };
    const menu = selectionMenu();
    menu.querySelector("[name=selection]").value = text;
    document.getElementById("selection-quote").disabled = !selected.comments;
    menu.showPopover();
    const at = [...range.getClientRects()].at(-1) ?? range.getBoundingClientRect();
    menu.style.left = `${Math.max(8, Math.min(at.right, innerWidth - menu.offsetWidth - 8))}px`;
    menu.style.top = `${Math.max(8, Math.min(at.bottom + 6, innerHeight - menu.offsetHeight - 8))}px`;
  };
  const quote = () => {
    const field = newComment();
    const here = field?.form.getAttribute("hx-post") === selected.comments;
    if (here && field.matches(":disabled")) return;
    htmx.ajax("POST", `${selected.comments}/quote`, {
      source: document.getElementById("selection-quote"),
      target: here ? field.form : document.getElementById("dialog"),
      swap: here ? "outerHTML" : "innerHTML",
      values: here ? { selection: selected.text, draft: field.value } : { selection: selected.text },
    });
  };
  document.addEventListener("htmx:after:swap", (event) => {
    if (!event.detail.ctx.request.action.endsWith("/comments/quote")) return;
    const field = document.querySelector("#comment-new textarea") ?? newComment();
    if (field === newComment()) sessionStorage.setItem(draftKey(), field.value);
    field.focus();
    field.setSelectionRange(field.value.length, field.value.length);
    field.scrollTop = field.scrollHeight;
  });
  // A click on a button, or Shift alone, leaves the selection as it is. Only a
  // press that changed it opens the menu, or a closed menu comes back.
  let changedSelection = false;
  document.addEventListener("selectionchange", () => { changedSelection = true; });
  // The browser reports a change after the key, and clears the selection after
  // the button of a click goes up.
  const openChangedSelection = () => setTimeout(() => { if (changedSelection) openSelectionMenu(); });
  document.addEventListener("pointerup", ({ target }) => {
    if (!selectionMenu().contains(target)) openChangedSelection();
  });
  document.addEventListener("keyup", ({ key, shiftKey }) => {
    if (key === "Shift" || (shiftKey && key.startsWith("Arrow"))) openChangedSelection();
  });
  document.addEventListener("pointerdown", ({ target }) => {
    changedSelection = false;
    if (!selectionMenu().contains(target)) closeSelectionMenu();
  });
  document.addEventListener("mousedown", (event) => {
    if (selectionMenu().contains(event.target)) event.preventDefault();
  });
  document.addEventListener("click", ({ target }) => {
    if (!selectionMenu().contains(target) || !target.matches("button")) return;
    if (target.dataset.does === "selection.search") location.assign(`/search?${new URLSearchParams({ q: selected.text.trim().replace(/\s+/g, " ") })}`);
    if (target.id === "selection-quote") quote();
    // "selection.close-menu" does no more than this.
    closeSelectionMenu();
  });
  document.addEventListener("keydown", ({ key, repeat }) => {
    if (key === "Shift" && !repeat) changedSelection = false;
    if (key === "Escape") closeSelectionMenu();
  });

  // htmx puts a filter in the address after its answer only, so one typed while
  // the server was away is not there yet.
  const loadAgain = () => {
    const filter = document.querySelector(`form[role=search][action="${location.pathname}"] [name=q]`);
    if (filter) {
      const address = new URL(location.href);
      address.searchParams.set("q", filter.value);
      history.replaceState(history.state, "", address);
    }
    location.reload();
  };

  // A post of this page can open the new store itself. The page waits for the
  // answer, and one that leads to another page leaves nothing to decide.
  const posts = new Set();
  let leaving = false;
  let newStore = "";

  const leaveOldStore = () => {
    if (!newStore || posts.size > 0 || leaving) return;
    // The first part of the number is one process of the app.
    const switched = newStore.split("-")[0] === page.store.split("-")[0];
    if (hasChangedText()) {
      const why = !switched ? "taskmgr-ui was started again"
        : page.storeName ? `This page belongs to the store ${page.storeName}, which is not open now`
        : "A store was opened in another tab";
      show(`${why}, so this page cannot save. Copy your text and load the page again.`);
    } else if (switched) {
      location.assign("/board");
    } else {
      loadAgain();
    }
  };

  document.addEventListener("htmx:before:request", (event) => {
    const { ctx } = event.detail;
    if (ctx.request.method === "POST") posts.add(ctx);
  });
  document.addEventListener("htmx:finally:request", (event) => {
    const { ctx } = event.detail;
    if (!posts.delete(ctx)) return;
    leaving ||= Boolean(ctx.hx?.redirect);
    leaveOldStore();
  });

  const receive = (event) => {
    since = event.lastEventId;
    const [topic, value] = event.data.split(" ");
    if (topic === "theme") page.theme = value;
    if (topic === "store" && value !== page.store) {
      following = false;
      stream.close();
      newStore = value;
      leaveOldStore();
    }
    for (const region of document.querySelectorAll("[data-topics]")) {
      if (region.dataset.topics.split(" ").includes(topic)) refresh(region.id);
    }
  };

  // The bar waits a little longer than the first new try.
  const awaitStream = () => {
    lost ||= setTimeout(() => {
      document.getElementById("lost").hidden = false;
    }, 3500);
  };

  // The stream names the chat that the page shows, so its answer needs no notice.
  const shownChat = () => (chat.open ? chat.number : "");
  let streamChat = "";
  const connect = () => {
    clearTimeout(retry);
    stream?.close();
    streamChat = shownChat();
    stream = new EventSource(`/events?${new URLSearchParams({ since, chat: streamChat })}`);
    awaitStream();
    stream.onopen = () => {
      clearTimeout(lost);
      lost = 0;
      document.getElementById("lost").hidden = true;
    };
    stream.onmessage = receive;
    // The browser gives a stream up after some errors, so each try is a new
    // one.
    stream.onerror = () => {
      stream.close();
      awaitStream();
      retry = setTimeout(connect, 3000);
    };
  };

  // A connected page is a visible page.
  const follow = () => {
    if (!following) return;
    if (document.visibilityState === "visible") {
      connect();
      return;
    }
    clearTimeout(retry);
    clearTimeout(lost);
    lost = 0;
    stream?.close();
  };
  const followChat = () => {
    if (streamChat !== shownChat()) follow();
  };
  document.addEventListener("visibilitychange", follow);
  follow();
  loadChat();
})();
