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
    const chat = { number: "", open: false, dropped: [], mayChange: false, text: "", sends: [], known: [], taken: null, ...JSON.parse(text) };
    let recalled = 0;
    // A send is { number, text, before }: the text that a request sent from the chat
    // with this number, and how many prompts the tab knew then. A prompt that came
    // later is not among these. chat.sends holds the sends that still run or got no
    // answer.
    const running = new Set();
    // The transcript is not on the page beside the Sessions list, and comes some
    // time after an answer, so the tab keeps the marks that it saw.
    const know = (...marks) => {
      for (const mark of marks) if (!chat.known.includes(mark)) chat.known.push(mark);
    };
    // The server took the sent text as the prompt with this mark. The text comes
    // back into an empty field when the transcript says that the agent did not
    // get that prompt.
    const take = ({ number, text }, prompt) => {
      if (!text) return;
      if (chat.text === text) chat.text = "";
      if (number === chat.number) chat.taken = { prompt, text };
    };
    const returnRefused = (prompts) => {
      know(...prompts.map(({ prompt }) => prompt));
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
      // The caller gives the send back to sendEnds. Send and Terminal can run at
      // the same time.
      sendBegins() {
        const send = { number: chat.number, text: chat.text, before: chat.known.length };
        running.add(send);
        chat.sends.push(send);
        return send;
      },
      // prompt is the mark of the prompt that the server made of the text, and
      // answered says that it did answer. Without an answer nobody knows here
      // whether it took the text, until a later prompt replaces it.
      sendEnds(send, { answered, prompt }, prompts) {
        running.delete(send);
        if (answered) chat.sends = chat.sends.filter((other) => other !== send);
        if (!prompt) return;
        chat.sends = chat.sends.filter((other) => running.has(other));
        know(prompt);
        take(send, prompt);
        returnRefused(prompts);
      },
      returnRefused,
      // mayChange is the switch as the server drew it, for a chat that is new to
      // the tab.
      drawn({ number, mayChange, prompts }) {
        // A page left before the answer does not know that the server took the text.
        // An equal prompt from before the send, or of another chat, is not that text.
        const last = prompts.at(-1);
        const at = chat.known.indexOf(last?.prompt);
        const oneLine = (text) => text.trim().split(/\s*\n\s*/).join(" ");
        const send = number === chat.number && last
          && chat.sends.find(({ text, before }) => oneLine(text) === last.text && (at < 0 || at >= before));
        if (number !== chat.number) Object.assign(chat, { number, dropped: [], mayChange });
        chat.open = true;
        if (send) take(send, last.prompt);
        chat.sends = [];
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

  // The tab keeps the text of a new comment that it sent until the answer comes. A
  // comment is { id, text }. What is kept is { text, ids, undrawn }: the comments
  // that had this text before, and the count of the ones that the server took and
  // the page did not draw yet.
  const newOnes = ({ text, ids }, comments) =>
    comments.filter((comment) => comment.text === text.trim() && !ids.includes(comment.id)).length;
  const makeSentComments = () => {
    const taken = new Map();
    return {
      send({ typed, comments }) {
        const { ids, undrawn } = taken.get(typed.trim())
          ?? { ids: comments.filter(({ text }) => text === typed.trim()).map(({ id }) => id), undrawn: 0 };
        return { text: typed, ids, undrawn };
      },
      // sent is null when the page found the comment before the answer came.
      taken(sent) {
        if (sent) taken.set(sent.text.trim(), { ...sent, undrawn: sent.undrawn + 1 });
      },
      drawn(comments) {
        for (const [text, sent] of taken) if (newOnes(sent, comments) >= sent.undrawn) taken.delete(text);
      },
    };
  };
  // A page left before the answer does not get it, so the next one looks for a new
  // comment with the text. A send that still runs on this page has its answer to
  // come. sent is what send gave, null for none, and typed is the text in the
  // field.
  const settleComment = ({ sent, typed, sending, comments }) => {
    const there = !sending && sent !== null && newOnes(sent, comments) > sent.undrawn;
    return { dropSent: there, dropDraft: there && typed === sent.text };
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

  return { makeRefreshes, makeChat, makeSentComments, settleComment, makeStoreSwitch };
})();
