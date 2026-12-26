package core

import (
	"slices"
	"strings"
	"unicode"

	"github.com/hk9890/task-manager-ui/internal/domain"
)

// QueryLimit is the longest query a surface holds, in runes.
const QueryLimit = 64

// Query is the filter text of a list, and what it matches.
type Query struct {
	text string
	// words is text split on whitespace and lower-cased, kept so a filter pass
	// does not split the text again for every row.
	words []string
}

// Text is the query as typed. It never starts with whitespace, so a non-empty
// text holds at least one word.
func (q Query) Text() string {
	return q.text
}

// Empty reports whether there is nothing to filter by and nothing to clear.
func (q Query) Empty() bool {
	return q.text == ""
}

// Set stores text as one line of at most QueryLimit runes, and reports whether
// the text is different afterwards. A paste can carry line breaks and tabs;
// each becomes a space.
func (q *Query) Set(text string) (changed bool) {
	before := q.text
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, text)
	text = strings.TrimLeft(text, " ")
	if runes := []rune(text); len(runes) > QueryLimit {
		text = string(runes[:QueryLimit])
	}
	q.text = text
	q.words = strings.Fields(strings.ToLower(text))
	return q.text != before
}

// Words is the words of the query, lower-cased.
func (q Query) Words() []string {
	return q.words
}

// Matches reports whether every word of the query is in the issue's title or
// its ID, whatever the case. An empty query matches every issue.
func (q Query) Matches(issue domain.IssueSummary) bool {
	return q.MatchesAny(issue.Title, issue.ID)
}

// MatchesAny reports whether every word of the query is in one of texts,
// whatever the case. An empty query matches.
func (q Query) MatchesAny(texts ...string) bool {
	folded := make([]string, len(texts))
	for i, text := range texts {
		folded[i] = strings.ToLower(text)
	}
	for _, word := range q.words {
		if !slices.ContainsFunc(folded, func(text string) bool { return strings.Contains(text, word) }) {
			return false
		}
	}
	return true
}

// MatchRun is a stretch of a text that is all matched or all not.
type MatchRun struct {
	Text    string
	Matched bool
}

// MatchRuns splits text into runs, and marks every occurrence of a word in it,
// whatever the case. The runs joined are text.
func MatchRuns(text string, words []string) []MatchRun {
	runes := []rune(text)
	folded := foldRunes(runes)
	matched := make([]bool, len(runes))
	for _, word := range words {
		needle := foldRunes([]rune(word))
		for start := 0; len(needle) > 0 && start+len(needle) <= len(folded); start++ {
			if slices.Equal(folded[start:start+len(needle)], needle) {
				for i := range needle {
					matched[start+i] = true
				}
			}
		}
	}

	var runs []MatchRun
	for start := 0; start < len(runes); {
		end := start
		for end < len(runes) && matched[end] == matched[start] {
			end++
		}
		runs = append(runs, MatchRun{Text: string(runes[start:end]), Matched: matched[start]})
		start = end
	}
	return runs
}

// foldRunes lower-cases rune by rune, so an index into the result is an index
// into runes. strings.ToLower can change the length of the text.
func foldRunes(runes []rune) []rune {
	folded := make([]rune, len(runes))
	for i, r := range runes {
		folded[i] = unicode.ToLower(r)
	}
	return folded
}

// Filter returns the issues the query matches, in the order they came. It is
// issues itself for an empty query.
func (q Query) Filter(issues []domain.IssueSummary) []domain.IssueSummary {
	if q.Empty() {
		return issues
	}
	matched := make([]domain.IssueSummary, 0, len(issues))
	for _, issue := range issues {
		if q.Matches(issue) {
			matched = append(matched, issue)
		}
	}
	return matched
}

// FilterAgents returns the agent rows the query matches, in the order they
// came: on the agent's title, label and activity, and the ID and title of its
// issue. It is rows itself for an empty query.
func (q Query) FilterAgents(rows []AgentRow) []AgentRow {
	if q.Empty() {
		return rows
	}
	return slices.DeleteFunc(slices.Clone(rows), func(r AgentRow) bool {
		texts := []string{r.Agent.Title(), r.Agent.Label, r.Agent.Activity}
		if r.Issue != nil {
			texts = append(texts, r.Issue.ID, r.Issue.Title)
		}
		return !q.MatchesAny(texts...)
	})
}
