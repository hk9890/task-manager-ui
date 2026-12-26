// The script of the web interface. It holds no rule about issues or agents.
(() => {
  "use strict";

  const answers = {
    401: "This browser is not logged in any more. Open the current address of taskmgr-ui.",
    403: "taskmgr-ui refused the request. Open the address that it printed.",
    404: "taskmgr-ui does not know this address.",
    409: "This page shows a store that is not open now, or taskmgr-ui was started again. Load the page again.",
  };

  const show = (text) => {
    const line = document.createElement("p");
    line.textContent = text;
    document.getElementById("notices").replaceChildren(line);
  };

  // htmx swaps no error but a 422, so the page keeps its rows and its typed
  // text (the htmx-config of layout.html).
  document.addEventListener("htmx:response:error", (event) => {
    const { response, text } = event.detail.ctx;
    if (response.status >= 500) {
      show(text);
    } else if (response.status !== 422) {
      show(answers[response.status] ?? `taskmgr-ui did not accept the request (${response.status}).`);
    }
  });

  document.addEventListener("htmx:error", () => {
    show("No connection to taskmgr-ui.");
  });

  // htmx reports a swap for a refused request too, of nothing.
  document.addEventListener("htmx:after:swap", (event) => {
    if (event.detail.ctx?.response.status < 400) {
      document.getElementById("notices").replaceChildren();
    }
  });

  // The tab keeps the address and the scroll position of the list it showed
  // last. The back link of an issue leads there, also after a chain of issues.
  const kept = JSON.parse(sessionStorage.getItem("list"));
  const back = document.querySelector("[data-back]");
  if (back && kept) {
    back.href = kept.address;
    back.addEventListener("click", (event) => {
      if (!event.ctrlKey && !event.metaKey && !event.shiftKey) {
        sessionStorage.setItem("back", kept.address);
      }
    });
  }
  if (document.querySelector("[data-list]")) {
    if (sessionStorage.getItem("back") === location.pathname + location.search) {
      scrollTo(0, kept.scroll);
    }
    sessionStorage.removeItem("back");
    addEventListener("pagehide", () => {
      sessionStorage.setItem("list", JSON.stringify({ address: location.pathname + location.search, scroll: scrollY }));
    });
  }
})();
