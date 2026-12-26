// The state rules of app.js, with no access to the page: a rule takes what
// happened and what the page shows, and returns what to do. The tests run it
// without a browser (rules_test.go).
const rules = (() => {
  "use strict";

  // A region is read again 100 ms after a change, and never while another
  // request for it runs: that one can be of an older filter, or from before the
  // change. The caller starts the 100 ms when a call returns true, and asks
  // mayRead at their end.
  const makeRefreshes = () => {
    const regions = new Map();
    let following = true;
    const stateOf = (id) => {
      if (!regions.has(id)) regions.set(id, { requests: 0, due: false, waiting: false });
      return regions.get(id);
    };
    const startWait = (state) => {
      if (!state.due || state.waiting) return false;
      state.waiting = true;
      return true;
    };
    return {
      changed(id) {
        const state = stateOf(id);
        state.due = true;
        return startWait(state);
      },
      requestBegins(id) {
        stateOf(id).requests++;
      },
      requestEnds(id) {
        const state = stateOf(id);
        state.requests = Math.max(0, state.requests - 1);
        return startWait(state);
      },
      released: (id) => startWait(stateOf(id)),
      mayRead(id, { drawn, held }) {
        const state = stateOf(id);
        state.waiting = false;
        if (!drawn || !following || state.requests > 0 || held) return false;
        state.due = false;
        return true;
      },
      stop() {
        following = false;
      },
      isFollowing: () => following,
    };
  };

  // What a tab keeps of the agent panel, from the text that kept gave, null for
  // none. A prompt is { text, prompt, refused }: a turn of the operator in the
  // transcript, with its mark.
  const makeChat = (text) => {
    const chat = { number: "", open: false, dropped: [], mayChange: false, text: "", sent: "", taken: null, ...JSON.parse(text) };
    let recalled = 0;
    // The server took the sent text as the prompt with this mark. The text comes
    // back into an empty field when the transcript says that the agent did not
    // get that prompt.
    const take = (prompt) => {
      if (!chat.sent) return;
      if (chat.text === chat.sent) chat.text = "";
      chat.taken = { prompt, text: chat.sent };
      chat.sent = "";
    };
    const returnRefused = (prompts) => {
      if (!prompts.some(({ refused, prompt }) => refused && prompt === chat.taken?.prompt)) return false;
      chat.text ||= chat.taken.text;
      chat.taken = null;
      return true;
    };
    return {
      state: () => ({ ...chat, dropped: [...chat.dropped] }),
      kept: () => JSON.stringify(chat),
      write(text) {
        chat.text = text;
      },
      allow(mayChange) {
        chat.mayChange = mayChange;
      },
      drop(chip) {
        chat.dropped.push(chip);
      },
      hide() {
        chat.open = false;
      },
      send() {
        chat.sent = chat.text;
      },
      taken(prompt, prompts) {
        take(prompt);
        returnRefused(prompts);
      },
      returnRefused,
      // mayChange is the switch as the server drew it, for a chat that is new to
      // the tab.
      drawn({ number, mayChange, prompts }) {
        if (number !== chat.number) Object.assign(chat, { number, dropped: [], mayChange });
        chat.open = true;
        // A page left before the answer does not know that the server took the text.
        const last = prompts.at(-1);
        if (last?.text === chat.sent.trim().split(/\s*\n\s*/).join(" ")) take(last.prompt);
        chat.sent = "";
        returnRefused(prompts);
      },
      // Up in an empty field recalls the last prompt, and again an earlier one.
      // null leaves the key to the field.
      recall(key, value, prompts) {
        const sent = [...prompts.map(({ text }) => text), ""];
        if (value === "") recalled = sent.length - 1;
        const next = recalled + (key === "ArrowUp" ? -1 : 1);
        if (value !== sent[recalled] || sent[next] === undefined) return null;
        recalled = next;
        return sent[next];
      },
    };
  };

  // The tab keeps the text of a new comment that it sent until the answer comes.
  // A page left before that does not get the answer, so the next one looks for
  // the text in the comments. A send that still runs on this page has its answer
  // to come. sent is null for none, and typed is the text in the field.
  const settleComment = ({ sent, typed, sending, comments }) => {
    const there = !sending && sent !== null && comments.includes(sent.trim());
    return { dropSent: there, dropDraft: there && typed === sent };
  };

  // A page of a store that is not open any more. A post of the page can open the
  // new store itself: the page waits for the answer, and one that leads to
  // another page leaves nothing to decide. request is any value that is the same
  // at both ends of a post.
  const makeStoreSwitch = ({ number, name }) => {
    const posts = new Set();
    let leaving = false;
    let opened = "";
    return {
      postBegins(request) {
        posts.add(request);
      },
      // The caller asks next when postEnds or opens returns true.
      postEnds(request, redirects) {
        if (!posts.delete(request)) return false;
        leaving ||= redirects;
        return true;
      },
      opens(store) {
        if (store === number) return false;
        opened = store;
        return true;
      },
      next(hasChangedText) {
        if (!opened || posts.size > 0 || leaving) return { does: "nothing" };
        // The first part of the number is one process of the app.
        const switched = opened.split("-")[0] === number.split("-")[0];
        if (!hasChangedText) return { does: switched ? "open-board" : "load-again" };
        const why = !switched ? "taskmgr-ui was started again"
          : name ? `This page belongs to the store ${name}, which is not open now`
          : "A store was opened in another tab";
        return { does: "tell", text: `${why}, so this page cannot save. Copy your text and load the page again.` };
      },
    };
  };

  return { makeRefreshes, makeChat, settleComment, makeStoreSwitch };
})();
