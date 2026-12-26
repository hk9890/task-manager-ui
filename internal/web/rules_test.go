package web

import (
	"cmp"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/dop251/goja"
)

// rulesDeadline ends a run of rules.js that hangs.
const rulesDeadline = 3 * time.Second

var compileRules = sync.OnceValues(func() (*goja.Program, error) {
	script, err := staticFiles.ReadFile("static/rules.js")
	if err != nil {
		return nil, err
	}
	return goja.Compile("rules.js", string(script), false)
})

// ruleStep is one call on the rules, and what it returns as JSON: "" for
// nothing.
type ruleStep struct{ call, want string }

// ruleCases runs the steps of each case in order, after setup, in a script
// engine that has rules.js and no page.
func ruleCases(t *testing.T, setup string, cases map[string][]ruleStep) {
	t.Helper()
	for name, steps := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			program, err := compileRules()
			if err != nil {
				t.Fatal(err)
			}
			vm := goja.New()
			deadline := time.AfterFunc(rulesDeadline, func() { vm.Interrupt("the script does not end") })
			defer deadline.Stop()
			if _, err := vm.RunProgram(program); err != nil {
				t.Fatal(err)
			}
			if _, err := vm.RunString(setup); err != nil {
				t.Fatal(err)
			}
			for i, step := range steps {
				got, err := vm.RunString("JSON.stringify(" + step.call + ")")
				if err != nil {
					t.Fatalf("step %d, %s: %v", i+1, step.call, err)
				}
				if want := cmp.Or(step.want, "undefined"); got.String() != want {
					t.Fatalf("step %d, %s: %s, want %s", i+1, step.call, got, want)
				}
			}
		})
	}
}

// What needs a browser is in app.js, so that these tests reach every rule.
func TestTheRulesUseNoBrowser(t *testing.T) {
	t.Parallel()

	browser := regexp.MustCompile(`\b(?:document|window|sessionStorage|setTimeout|htmx|location)\b`)
	if found := browser.FindAllString(readAsset(t, "rules.js"), -1); found != nil {
		t.Errorf("rules.js names %q", found)
	}
	assertHas(t, newHarness(t, t.TempDir()).get("/board").Body.String(),
		"<script src=\"/static/rules.js\" defer></script>\n<script src=\"/static/app.js\" defer></script>")
}

func TestRefreshesOfARegion(t *testing.T) {
	t.Parallel()

	ruleCases(t, `
		const r = rules.makeRefreshes();
		const free = { drawn: true, held: false }, held = { drawn: true, held: true }, gone = { drawn: false, held: false };
	`, map[string][]ruleStep{
		"changes within the wait give one read": {
			{`r.changed("region")`, "true"},
			{`r.changed("region")`, "false"},
			{`r.mayRead("region", free)`, "true"},
			{`r.requestBegins("region")`, ""},
			{`r.requestEnds("region")`, "false"},
			{`r.changed("region")`, "true"},
		},
		"a change during a request": {
			{`r.requestBegins("region")`, ""},
			{`r.changed("region")`, "true"},
			{`r.mayRead("region", free)`, "false"},
			{`r.requestEnds("region")`, "true"},
			{`r.mayRead("region", free)`, "true"},
		},
		"a request that ends within the wait": {
			{`r.requestBegins("region")`, ""},
			{`r.changed("region")`, "true"},
			{`r.requestEnds("region")`, "false"},
			{`r.mayRead("region", free)`, "true"},
		},
		"two requests at once": {
			{`r.requestBegins("region")`, ""},
			{`r.requestBegins("region")`, ""},
			{`r.changed("region")`, "true"},
			{`r.requestEnds("region")`, "false"},
			{`r.mayRead("region", free)`, "false"},
			{`r.requestEnds("region")`, "true"},
			{`r.mayRead("region", free)`, "true"},
		},
		"an end with no begin is not counted": {
			{`r.requestEnds("region")`, "false"},
			{`r.requestBegins("region")`, ""},
			{`r.changed("region")`, "true"},
			{`r.mayRead("region", free)`, "false"},
		},
		"a hold during the wait": {
			{`r.changed("region")`, "true"},
			{`r.mayRead("region", held)`, "false"},
			{`r.released("region")`, "true"},
			{`r.mayRead("region", free)`, "true"},
			{`r.released("region")`, "false"},
		},
		"a change during a hold": {
			{`r.changed("region")`, "true"},
			{`r.mayRead("region", held)`, "false"},
			{`r.changed("region")`, "true"},
			{`r.released("region")`, "false"},
			{`r.mayRead("region", free)`, "true"},
		},
		"a hold that ends with a request on its way": {
			{`r.requestBegins("region")`, ""},
			{`r.changed("region")`, "true"},
			{`r.mayRead("region", held)`, "false"},
			{`r.released("region")`, "true"},
			{`r.mayRead("region", free)`, "false"},
			{`r.requestEnds("region")`, "true"},
			{`r.mayRead("region", free)`, "true"},
		},
		"a hold with no change": {
			{`r.released("region")`, "false"},
		},
		"two regions": {
			{`r.requestBegins("region")`, ""},
			{`r.changed("region")`, "true"},
			{`r.changed("notices")`, "true"},
			{`r.mayRead("region", free)`, "false"},
			{`r.mayRead("notices", free)`, "true"},
			{`r.requestEnds("notices")`, "false"},
			{`r.requestEnds("region")`, "true"},
		},
		"a region that is not drawn yet": {
			{`r.changed("transcript")`, "true"},
			{`r.mayRead("transcript", gone)`, "false"},
			{`r.requestBegins("transcript")`, ""},
			{`r.requestEnds("transcript")`, "true"},
			{`r.mayRead("transcript", free)`, "true"},
		},
		"a request that ends after the page follows no more": {
			{`r.isFollowing()`, "true"},
			{`r.requestBegins("region")`, ""},
			{`r.changed("region")`, "true"},
			{`r.stop()`, ""},
			{`r.isFollowing()`, "false"},
			{`r.requestEnds("region")`, "false"},
			{`r.mayRead("region", free)`, "false"},
		},
	})
}

func TestThePromptOfThePanel(t *testing.T) {
	t.Parallel()

	// end is an answer with the mark of a prompt, "" for an answer with none, or no
	// answer at all.
	ruleCases(t, `
		let c = rules.makeChat(null);
		const sends = {};
		const you = (text, prompt, refused = false) => ({ text, prompt, refused });
		const show = (prompts, number) => c.drawn({ number, mayChange: false, prompts });
		const begin = (button) => { sends[button] = c.sendBegins(); };
		const end = (button, prompt, prompts = []) => c.sendEnds(sends[button], { answered: prompt !== undefined, prompt }, prompts);
		const refuse = (button) => end(button, "");
		const texts = () => { const { text, sends, taken } = c.state(); return [text, sends.map((send) => send.text), taken]; };
		const nextPage = () => { c = rules.makeChat(c.kept()); };
	`, map[string][]ruleStep{
		"the server takes the text": {
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`texts()`, `["Why?",["Why?"],null]`},
			{`end("send", "1")`, ""},
			{`texts()`, `["",[],{"prompt":"1","text":"Why?"}]`},
			{`c.returnRefused([you("Why?", "1")])`, `false`},
			{`texts()`, `["",[],{"prompt":"1","text":"Why?"}]`},
		},
		"the operator types on during the send": {
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`c.write("Why? And")`, ""},
			{`end("send", "1")`, ""},
			{`texts()`, `["Why? And",[],{"prompt":"1","text":"Why?"}]`},
		},
		"Terminal with an empty field": {
			{`begin("terminal")`, ""},
			{`c.write("Why?")`, ""},
			{`end("terminal", "1")`, ""},
			{`texts()`, `["Why?",[],null]`},
		},
		"a refused prompt comes back into an empty field, once": {
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`end("send", "1")`, ""},
			{`c.returnRefused([you("Why?", "1", true)])`, `true`},
			{`texts()`, `["Why?",[],null]`},
			{`c.write("")`, ""},
			{`c.returnRefused([you("Why?", "1", true)])`, `false`},
			{`texts()`, `["",[],null]`},
		},
		"a refused prompt leaves the text in the field": {
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`end("send", "1")`, ""},
			{`c.write("Next")`, ""},
			{`c.returnRefused([you("Why?", "1", true)])`, `true`},
			{`texts()`, `["Next",[],null]`},
		},
		"the transcript says refused before the answer to the send": {
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`c.returnRefused([you("Why?", "1", true)])`, `false`},
			{`end("send", "1", [you("Why?", "1", true)])`, ""},
			{`texts()`, `["Why?",[],null]`},
		},
		"a prompt sent twice": {
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`end("send", "1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`end("send", "2", [you("Go on", "1", true)])`, ""},
			{`texts()`, `["",[],{"prompt":"2","text":"Go on"}]`},
			{`c.returnRefused([you("Go on", "1", true), you("Go on", "2")])`, `false`},
			{`c.returnRefused([you("Go on", "1"), you("Go on", "2", true)])`, `true`},
			{`texts()`, `["Go on",[],null]`},
		},
		"a page left before the answer, and the server has the text": {
			{`show([you("Hi", "1")], "p-1")`, ""},
			{`c.write("Why does \n  it fail?\n")`, ""},
			{`begin("send")`, ""},
			{`nextPage()`, ""},
			{`show([you("Hi", "1"),you("Why does it fail?", "2")], "p-1")`, ""},
			{`texts()`, `["",[],{"prompt":"2","text":"Why does \n  it fail?\n"}]`},
			{`nextPage()`, ""},
			{`c.returnRefused([you("Why does it fail?", "2", true)])`, `true`},
			{`texts()`, `["Why does \n  it fail?\n",[],null]`},
		},
		"a page left before the answer, and the agent refused the text": {
			{`show([], "p-1")`, ""},
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`nextPage()`, ""},
			{`show([you("Why?", "1", true)], "p-1")`, ""},
			{`texts()`, `["Why?",[],null]`},
		},
		"a page left before the answer, and the server has no such text": {
			{`show([], "p-1")`, ""},
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`nextPage()`, ""},
			{`show([you("Why?", "1"),you("Hi", "2")], "p-1")`, ""},
			{`texts()`, `["Why?",[],null]`},
		},
		"a page left before the answer, and the last prompt is an older one with this text": {
			{`show([you("Go on", "1")], "p-1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`nextPage()`, ""},
			{`show([you("Go on", "1")], "p-1")`, ""},
			{`texts()`, `["Go on",[],null]`},
		},
		"a page left before the answer, and the server has the text a second time": {
			{`show([you("Go on", "1")], "p-1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`nextPage()`, ""},
			{`show([you("Go on", "1"),you("Go on", "2")], "p-1")`, ""},
			{`texts()`, `["",[],{"prompt":"2","text":"Go on"}]`},
		},
		"a page left after an update showed the prompt, and before the answer": {
			{`show([], "p-1")`, ""},
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`c.returnRefused([you("Why?", "1")])`, `false`},
			{`nextPage()`, ""},
			{`show([you("Why?", "1")], "p-1")`, ""},
			{`texts()`, `["",[],{"prompt":"1","text":"Why?"}]`},
		},
		"a clock that went back": {
			{`show([you("Hi", "5")], "p-1")`, ""},
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`nextPage()`, ""},
			{`show([you("Hi", "5"),you("Why?", "2")], "p-1")`, ""},
			{`texts()`, `["",[],{"prompt":"2","text":"Why?"}]`},
		},
		"another chat has a prompt with the sent text": {
			{`show([], "p-1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`end("send")`, ""},
			{`show([you("Go on", "1")], "p-2")`, ""},
			{`texts()`, `["Go on",[],null]`},
		},
		"the server refused the text, and another tab sent it since": {
			{`show([], "p-1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`refuse("send")`, ""},
			{`texts()`, `["Go on",[],null]`},
			{`show([you("Go on", "1")], "p-1")`, ""},
			{`texts()`, `["Go on",[],null]`},
		},
		"a send with no answer beside the Sessions list": {
			{`show([you("Go on", "1")], "p-1")`, ""},
			{`show([], "p-1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`end("send")`, ""},
			{`texts()`, `["Go on",["Go on"],null]`},
			{`show([you("Go on", "1")], "p-1")`, ""},
			{`texts()`, `["Go on",[],null]`},
		},
		"a second send with no answer, before the first prompt is drawn": {
			{`show([], "p-1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`end("send", "1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`end("send")`, ""},
			{`show([you("Go on", "1")], "p-1")`, ""},
			{`c.state().text`, `"Go on"`},
		},
		"a send with no answer is over when a later one is taken": {
			{`show([], "p-1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`end("send")`, ""},
			{`begin("send")`, ""},
			{`end("send", "1")`, ""},
			{`texts()`, `["",[],{"prompt":"1","text":"Go on"}]`},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`refuse("send")`, ""},
			{`show([you("Go on", "1")], "p-1")`, ""},
			{`c.state().text`, `"Go on"`},
		},
		"Terminal refused while Send runs": {
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`begin("terminal")`, ""},
			{`refuse("terminal")`, ""},
			{`texts()`, `["Why?",["Why?"],null]`},
			{`end("send", "1")`, ""},
			{`texts()`, `["",[],{"prompt":"1","text":"Why?"}]`},
		},
		"a Send while Terminal runs": {
			{`begin("terminal")`, ""},
			{`c.write("Why?")`, ""},
			{`begin("send")`, ""},
			{`end("send", "1")`, ""},
			{`texts()`, `["",[""],{"prompt":"1","text":"Why?"}]`},
			{`end("terminal", "")`, ""},
			{`texts()`, `["",[],{"prompt":"1","text":"Why?"}]`},
		},
		"Terminal after a send with no answer that the server took": {
			{`show([], "p-1")`, ""},
			{`c.write("Go on")`, ""},
			{`begin("send")`, ""},
			{`end("send")`, ""},
			{`begin("terminal")`, ""},
			{`end("terminal", "")`, ""},
			{`show([you("Go on", "1")], "p-1")`, ""},
			{`texts()`, `["",[],{"prompt":"1","text":"Go on"}]`},
		},
		"the answer for an earlier chat after the one of this chat": {
			{`show([], "p-1")`, ""},
			{`c.write("First")`, ""},
			{`begin("send")`, ""},
			{`show([], "p-2")`, ""},
			{`c.write("Next")`, ""},
			{`begin("next")`, ""},
			{`end("next", "2")`, ""},
			{`end("send", "1")`, ""},
			{`c.returnRefused([you("Next", "2", true)])`, `true`},
			{`texts()`, `["Next",[],null]`},
		},
		"a new chat while the Send of the earlier one runs": {
			{`show([], "p-1")`, ""},
			{`c.write("First")`, ""},
			{`begin("send")`, ""},
			{`show([], "p-2")`, ""},
			{`c.write("Next")`, ""},
			{`begin("next")`, ""},
			{`end("send", "1")`, ""},
			{`c.state().text`, `"Next"`},
			{`end("next", "2")`, ""},
			{`texts()`, `["",[],{"prompt":"2","text":"Next"}]`},
		},
	})
}

func TestTheChatOfThePanel(t *testing.T) {
	t.Parallel()

	ruleCases(t, `
		let c = rules.makeChat(null);
		const nextPage = () => { c = rules.makeChat(c.kept()); };
		const shown = () => { const { number, open, dropped, mayChange, text } = c.state(); return [number, open, dropped, mayChange, text]; };
	`, map[string][]ruleStep{
		"a new tab": {
			{`shown()`, `["",false,[],false,""]`},
		},
		"a panel drawn for another chat": {
			{`c.drawn({ number: "p-1", mayChange: false, prompts: [] })`, ""},
			{`c.drop("issue demo-1")`, ""},
			{`c.allow(false)`, ""},
			{`c.write("Why?")`, ""},
			{`c.drawn({ number: "p-2", mayChange: true, prompts: [] })`, ""},
			{`shown()`, `["p-2",true,[],true,"Why?"]`},
		},
		"a panel drawn again": {
			{`c.drawn({ number: "p-1", mayChange: false, prompts: [] })`, ""},
			{`c.drop("a")`, ""},
			{`c.drop("b")`, ""},
			{`c.allow(true)`, ""},
			{`c.drawn({ number: "p-1", mayChange: false, prompts: [] })`, ""},
			{`shown()`, `["p-1",true,["a","b"],true,""]`},
		},
		"a panel hidden, and opened on the next page": {
			{`c.drawn({ number: "p-1", mayChange: true, prompts: [] })`, ""},
			{`c.drop("a")`, ""},
			{`c.write("Why?")`, ""},
			{`c.hide()`, ""},
			{`nextPage()`, ""},
			{`shown()`, `["p-1",false,["a"],true,"Why?"]`},
			{`c.drawn({ number: "p-1", mayChange: false, prompts: [] })`, ""},
			{`shown()`, `["p-1",true,["a"],true,"Why?"]`},
		},
		"the state is a copy": {
			{`c.state().dropped.push("a")`, "1"},
			{`c.state().dropped`, "[]"},
		},
	})
}

func TestTheRecallOfEarlierPrompts(t *testing.T) {
	t.Parallel()

	ruleCases(t, `
		const c = rules.makeChat(null);
		const sent = [{ text: "one" }, { text: "two" }];
	`, map[string][]ruleStep{
		"up to the first prompt and down to the empty field": {
			{`c.recall("ArrowUp", "", sent)`, `"two"`},
			{`c.recall("ArrowUp", "two", sent)`, `"one"`},
			{`c.recall("ArrowUp", "one", sent)`, "null"},
			{`c.recall("ArrowDown", "one", sent)`, `"two"`},
			{`c.recall("ArrowDown", "two", sent)`, `""`},
			{`c.recall("ArrowDown", "", sent)`, "null"},
		},
		"a typed text keeps its keys": {
			{`c.recall("ArrowUp", "typed", sent)`, "null"},
			{`c.recall("ArrowUp", "", sent)`, `"two"`},
			{`c.recall("ArrowUp", "two and more", sent)`, "null"},
			{`c.recall("ArrowDown", "two and more", sent)`, "null"},
		},
		"an emptied field starts at the last prompt again": {
			{`c.recall("ArrowUp", "", sent)`, `"two"`},
			{`c.recall("ArrowUp", "two", sent)`, `"one"`},
			{`c.recall("ArrowUp", "", [...sent, { text: "three" }])`, `"three"`},
		},
		"no prompt": {
			{`c.recall("ArrowUp", "", [])`, "null"},
			{`c.recall("ArrowDown", "", [])`, "null"},
		},
	})
}

func TestTheSentTextOfANewComment(t *testing.T) {
	t.Parallel()

	ruleCases(t, `
		const sent = rules.makeSentComments();
		const older = { id: "comment-1", text: "Older" };
		const done = (n) => ({ id: "comment-" + n, text: "Done." });
		const send = (comments) => sent.send({ typed: "Done.\n", comments });
		const settle = (sent, comments, facts) => rules.settleComment({ sent, typed: "Done.\n", sending: false, comments, ...facts });
	`, map[string][]ruleStep{
		"the comment is there": {
			{`settle(send([older]), [older, done(2)])`, `{"dropSent":true,"dropDraft":true}`},
		},
		"another text was typed since": {
			{`settle(send([older]), [older, done(2)], { typed: "Next" })`, `{"dropSent":true,"dropDraft":false}`},
		},
		"the comment is not there": {
			{`settle(send([older]), [older])`, `{"dropSent":false,"dropDraft":false}`},
		},
		"the answer to the send is to come": {
			{`settle(send([older]), [older, done(2)], { sending: true })`, `{"dropSent":false,"dropDraft":false}`},
		},
		"nothing was sent": {
			{`settle(null, [older])`, `{"dropSent":false,"dropDraft":false}`},
		},
		"an answer with nothing sent": {
			{`sent.taken(null)`, ""},
		},
		"an older comment has the text, and the server did not take the new one": {
			{`settle(send([older, done(2)]), [older, done(2)])`, `{"dropSent":false,"dropDraft":false}`},
		},
		"an older comment has the text, and the new one is there too": {
			{`settle(send([older, done(2)]), [older, done(2), done(3)])`, `{"dropSent":true,"dropDraft":true}`},
		},
		"an older comment with the text was deleted since": {
			{`settle(send([older, done(2)]), [older, done(3)])`, `{"dropSent":true,"dropDraft":true}`},
		},
		"a second comment with the text, before the first one is drawn": {
			{`sent.taken(send([older]))`, ""},
			{`settle(send([older]), [older, done(2)])`, `{"dropSent":false,"dropDraft":false}`},
			{`settle(send([older]), [older, done(2), done(3)])`, `{"dropSent":true,"dropDraft":true}`},
		},
		"a third comment with the text, before the others are drawn": {
			{`sent.taken(send([]))`, ""},
			{`sent.taken(send([]))`, ""},
			{`settle(send([]), [done(1), done(2)])`, `{"dropSent":false,"dropDraft":false}`},
			{`settle(send([]), [done(1), done(2), done(3)])`, `{"dropSent":true,"dropDraft":true}`},
		},
		"a comment with the text of one that was drawn and deleted": {
			{`sent.taken(send([older]))`, ""},
			{`sent.drawn([older])`, ""},
			{`send([older]).undrawn`, `1`},
			{`sent.drawn([older, done(2)])`, ""},
			{`settle(send([older]), [older, done(3)])`, `{"dropSent":true,"dropDraft":true}`},
		},
	})
}

func TestAPageOfAStoreThatIsNotOpen(t *testing.T) {
	t.Parallel()

	const (
		nothing = `{"does":"nothing"}`
		board   = `{"does":"open-board"}`
	)
	tell := func(why string) string {
		return `{"does":"tell","text":"` + why + `, so this page cannot save. Copy your text and load the page again."}`
	}
	ruleCases(t, `
		const s = rules.makeStoreSwitch({ number: "p-1", name: "demo" });
		const unnamed = rules.makeStoreSwitch({ number: "p-1", name: "" });
	`, map[string][]ruleStep{
		"a store switch": {
			{`s.opens("p-2")`, "true"},
			{`s.next(false)`, board},
		},
		"a store switch and changed text": {
			{`s.opens("p-2")`, "true"},
			{`s.next(true)`, tell("This page belongs to the store demo, which is not open now")},
		},
		"a first store and changed text": {
			{`unnamed.opens("p-2")`, "true"},
			{`unnamed.next(true)`, tell("A store was opened in another tab")},
		},
		"a restart of the app": {
			{`s.opens("q-1")`, "true"},
			{`s.next(false)`, `{"does":"load-again"}`},
		},
		"a restart of the app and changed text": {
			{`s.opens("q-1")`, "true"},
			{`s.next(true)`, tell("taskmgr-ui was started again")},
		},
		"the store of the page": {
			{`s.opens("p-1")`, "false"},
			{`s.next(false)`, nothing},
		},
		"a post with no store switch": {
			{`s.postBegins("save")`, ""},
			{`s.postEnds("save", false)`, "true"},
			{`s.next(false)`, nothing},
		},
		"a post that ends after the store event": {
			{`s.postBegins("save")`, ""},
			{`s.opens("p-2")`, "true"},
			{`s.next(false)`, nothing},
			{`s.postEnds("read", false)`, "false"},
			{`s.next(false)`, nothing},
			{`s.postEnds("save", false)`, "true"},
			{`s.next(false)`, board},
		},
		"two posts": {
			{`s.postBegins("save")`, ""},
			{`s.postBegins("launch")`, ""},
			{`s.opens("p-2")`, "true"},
			{`s.postEnds("launch", false)`, "true"},
			{`s.next(false)`, nothing},
			{`s.postEnds("save", false)`, "true"},
			{`s.next(false)`, board},
		},
		"a post that leads to another page after the store event": {
			{`s.postBegins("open")`, ""},
			{`s.opens("p-2")`, "true"},
			{`s.postEnds("open", true)`, "true"},
			{`s.next(false)`, nothing},
		},
		"a post that leads to another page before the store event": {
			{`s.postBegins("open")`, ""},
			{`s.postEnds("open", true)`, "true"},
			{`s.opens("p-2")`, "true"},
			{`s.next(true)`, nothing},
		},
		"a redirect stays on its way when another post ends": {
			{`s.postBegins("open")`, ""},
			{`s.postBegins("launch")`, ""},
			{`s.opens("p-2")`, "true"},
			{`s.postEnds("open", true)`, "true"},
			{`s.postEnds("launch", false)`, "true"},
			{`s.next(false)`, nothing},
		},
	})
}
