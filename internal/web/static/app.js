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

  // The region stays as it is while a card is dragged or its menu is open: a
  // refresh waits, and so does an answer that is on its way.
  let dragged = null;
  const openMenu = () => document.querySelector("#region :popover-open");
  let whenFree = Promise.withResolvers();
  const isHeld = () => dragged !== null || openMenu() !== null;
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

  // The menu closes when the focus leaves it, so it cannot hold the region
  // while the operator types a filter.
  document.addEventListener("toggle", letGo, true);
  document.addEventListener("focusin", ({ target }) => {
    const menu = openMenu();
    if (menu && !menu.contains(target) && !menu.parentElement.contains(target)) menu.hidePopover();
  });
  document.addEventListener("click", async ({ target }) => {
    const id = target.dataset?.copy;
    if (!id) return;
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
    [...document.querySelectorAll("form:not([role=search])")].filter((form) =>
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

  document.addEventListener("keydown", (event) => {
    // A refusal needs the dialog that sent the form.
    if (event.key === "Escape" && document.querySelector("dialog[open] fieldset:disabled")) event.preventDefault();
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

  // The foot of a page is the part that stays at the end of the window. The
  // notices stand over it, whatever its height.
  const feet = new ResizeObserver(([{ target }]) => {
    if (target.isConnected) document.documentElement.style.setProperty("--foot", `${target.offsetHeight}px`);
  });
  const followFoot = () => {
    const foot = document.querySelector("[data-foot]");
    feet.disconnect();
    if (foot) feet.observe(foot);
    else document.documentElement.style.removeProperty("--foot");
  };
  followFoot();
  document.addEventListener("htmx:after:swap", followFoot);

  // A dialog comes from the server when it is asked for, and goes when it
  // closes.
  document.addEventListener("htmx:after:swap", (event) => {
    if (event.detail.ctx.target.id === "dialog") event.detail.ctx.target.querySelector("dialog")?.showModal();
  });
  document.addEventListener("close", (event) => event.target.remove(), true);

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

  const connect = () => {
    clearTimeout(retry);
    stream?.close();
    stream = new EventSource(`/events?since=${encodeURIComponent(since)}`);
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
  document.addEventListener("visibilitychange", follow);
  follow();
})();
