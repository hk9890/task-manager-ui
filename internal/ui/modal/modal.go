// Package modal provides a reusable confirmation and input modal.
package modal

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/ui/overlay"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	// verticalMargin is the rows of the viewport the modal leaves blank, so
	// it does not touch the viewport's edges.
	verticalMargin = 2

	// frameLines is the rows of the modal around its body: the two borders
	// and the padding row inside each.
	frameLines = 4

	// maxRefusalLines is the most lines the refusal of a submit takes. A
	// short viewport gives it fewer (refusalLines).
	maxRefusalLines = 4
)

// ButtonVariant controls confirm button styling.
type ButtonVariant int

const (
	ButtonPrimary ButtonVariant = iota
	ButtonDanger
)

// InputConfig defines one modal input field.
type InputConfig struct {
	Key         string
	Label       string
	Placeholder string
	Value       string
	MaxLength   int
}

// Config controls modal rendering and behavior.
type Config struct {
	Title          string
	Message        string
	Inputs         []InputConfig
	ConfirmVariant ButtonVariant
	ConfirmText    string
	CancelText     string
	MinWidth       int
}

// SubmitMsg is emitted when confirm is triggered.
type SubmitMsg struct {
	Values map[string]string
}

// CancelMsg is emitted when cancel is triggered.
type CancelMsg struct{}

// Field identifies focused button field.
type Field int

const (
	FieldSave Field = iota
	FieldCancel
)

// KeyMap controls modal keyboard navigation.
type KeyMap struct {
	Next   []key.Binding
	Prev   []key.Binding
	Left   []key.Binding
	Right  []key.Binding
	Enter  []key.Binding
	Escape []key.Binding
}

// DefaultKeyMap provides sensible default bindings.
var DefaultKeyMap = KeyMap{
	Next: []key.Binding{
		key.NewBinding(key.WithKeys("tab")),
		key.NewBinding(key.WithKeys("down")),
	},
	Prev: []key.Binding{
		key.NewBinding(key.WithKeys("shift+tab")),
		key.NewBinding(key.WithKeys("up")),
	},
	Left:   []key.Binding{key.NewBinding(key.WithKeys("left"))},
	Right:  []key.Binding{key.NewBinding(key.WithKeys("right"))},
	Enter:  []key.Binding{key.NewBinding(key.WithKeys("enter"))},
	Escape: []key.Binding{key.NewBinding(key.WithKeys("esc"))},
}

// inputStyles draw an input's text and cursor in the terminal's own colours,
// and its placeholder in the muted role, as every other placeholder is. It
// reads the role when an input is built, so a dialog follows the theme.
func inputStyles() textinput.Styles {
	state := textinput.StyleState{Placeholder: lipgloss.NewStyle().Foreground(styles.TextMutedColor)}
	return textinput.Styles{
		Focused: state,
		Blurred: state,
		Cursor:  textinput.CursorStyle{Color: lipgloss.NoColor{}, Blink: true},
	}
}

// Model stores modal state.
type Model struct {
	config       Config
	keys         KeyMap
	inputs       []textinput.Model
	inputKeys    []string
	hasInputs    bool
	focusedInput int
	focusedField Field
	refusal      string
	width        int
	height       int
}

// New creates a modal with default key bindings.
func New(cfg Config) Model {
	return NewWithKeys(cfg, DefaultKeyMap)
}

// NewWithKeys creates a modal with custom key bindings. A danger modal opens
// with the focus on Cancel, so Enter alone does not destroy anything.
func NewWithKeys(cfg Config, km KeyMap) Model {
	m := Model{
		config:       cfg,
		keys:         km,
		hasInputs:    len(cfg.Inputs) > 0,
		focusedInput: 0,
		focusedField: FieldSave,
	}
	if cfg.ConfirmVariant == ButtonDanger {
		m.focusedField = FieldCancel
	}

	if m.hasInputs {
		m.inputs = make([]textinput.Model, len(cfg.Inputs))
		m.inputKeys = make([]string, len(cfg.Inputs))
		for i, inputCfg := range cfg.Inputs {
			ti := textinput.New()
			ti.SetStyles(inputStyles())
			ti.Placeholder = inputCfg.Placeholder
			ti.SetWidth(35)
			ti.Prompt = ""
			if inputCfg.MaxLength > 0 {
				ti.CharLimit = inputCfg.MaxLength
			}
			if inputCfg.Value != "" {
				ti.SetValue(inputCfg.Value)
			}
			if i == 0 {
				ti.Focus()
			}
			m.inputs[i] = ti
			m.inputKeys[i] = inputCfg.Key
		}
	} else {
		m.focusedInput = -1
	}

	return m
}

// BindingsFromConfig converts resolved modal keybindings into the modal KeyMap.
func BindingsFromConfig(keys config.ResolvedKeyBindings) KeyMap {
	if keys.IsZero() {
		return DefaultKeyMap
	}
	return KeyMap{
		Next:   newBindings(keys.Keys(config.ModalContext, config.ModalActionNext)...),
		Prev:   newBindings(keys.Keys(config.ModalContext, config.ModalActionPrev)...),
		Left:   newBindings(keys.Keys(config.ModalContext, config.ModalActionLeft)...),
		Right:  newBindings(keys.Keys(config.ModalContext, config.ModalActionRight)...),
		Enter:  newBindings(keys.Keys(config.ModalContext, config.ModalActionEnter)...),
		Escape: newBindings(keys.Keys(config.ModalContext, config.ModalActionEscape)...),
	}
}

// Init returns initial cursor blink command for input mode.
func (m Model) Init() tea.Cmd {
	if m.hasInputs {
		return textinput.Blink
	}
	return nil
}

// Update handles the keyboard and hands every other message to the focused
// input. SetSize is what sizes the modal.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if msg, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(msg, m.keys.Next...):
			m = m.nextField()
			return m, nil
		case key.Matches(msg, m.keys.Prev...):
			m = m.prevField()
			return m, nil
		case key.Matches(msg, m.keys.Left...):
			if m.focusedInput == -1 && m.focusedField == FieldCancel {
				m.focusedField = FieldSave
				return m, nil
			}
		case key.Matches(msg, m.keys.Right...):
			if m.focusedInput == -1 && m.focusedField == FieldSave {
				m.focusedField = FieldCancel
				return m, nil
			}
		case key.Matches(msg, m.keys.Enter...):
			if m.focusedInput >= 0 {
				m = m.nextField()
				return m, nil
			}
			if m.focusedField == FieldCancel {
				return m, func() tea.Msg { return CancelMsg{} }
			}
			return m, submitCmd(m.values())
		case key.Matches(msg, m.keys.Escape...):
			return m, func() tea.Msg { return CancelMsg{} }
		case msg.String() == "y":
			if m.focusedInput == -1 || !m.hasInputs {
				return m, submitCmd(m.values())
			}
		case msg.String() == "n":
			if m.focusedInput == -1 || !m.hasInputs {
				return m, func() tea.Msg { return CancelMsg{} }
			}
		}
	}

	if m.hasInputs && m.focusedInput >= 0 && m.focusedInput < len(m.inputs) {
		var cmd tea.Cmd
		m.inputs[m.focusedInput], cmd = m.inputs[m.focusedInput].Update(msg)
		return m, cmd
	}

	return m, nil
}

// submitCmd wraps an already-read value set in a Cmd.
//
// The values must be read before the Cmd is built, never inside it. Update has
// a value receiver, so a closure over m captures a copy whose inputs slice
// shares its backing array with the live model, and Bubble Tea runs every Cmd
// on its own goroutine. The shell clears showActionModal only when the
// resulting SubmitMsg arrives, so a keystroke in that window still routes to
// Update, which assigns a whole textinput.Model into that shared array while
// the closure iterates it — a data race under -race, and a torn read or a value
// typed after Enter without it.
func submitCmd(values map[string]string) tea.Cmd {
	return func() tea.Msg { return SubmitMsg{Values: values} }
}

func (m Model) values() map[string]string {
	values := make(map[string]string, len(m.inputs))
	for i, input := range m.inputs {
		values[m.inputKeys[i]] = input.Value()
	}
	return values
}

func (m Model) nextField() Model {
	if m.focusedInput >= 0 {
		m.inputs[m.focusedInput].Blur()
		if m.focusedInput < len(m.inputs)-1 {
			m.focusedInput++
			m.inputs[m.focusedInput].Focus()
		} else {
			m.focusedInput = -1
			m.focusedField = FieldSave
		}
		return m
	}

	if m.focusedField == FieldSave {
		m.focusedField = FieldCancel
		return m
	}

	if m.hasInputs {
		m.focusedInput = 0
		m.inputs[0].Focus()
	} else {
		m.focusedField = FieldSave
	}

	return m
}

func (m Model) prevField() Model {
	if m.focusedInput >= 0 {
		m.inputs[m.focusedInput].Blur()
		if m.focusedInput > 0 {
			m.focusedInput--
			m.inputs[m.focusedInput].Focus()
		} else {
			m.focusedInput = -1
			m.focusedField = FieldCancel
		}
		return m
	}

	if m.focusedField == FieldCancel {
		m.focusedField = FieldSave
		return m
	}

	if m.hasInputs {
		m.focusedInput = len(m.inputs) - 1
		m.inputs[m.focusedInput].Focus()
	} else {
		m.focusedField = FieldCancel
	}

	return m
}

// View renders the modal content without a background overlay.
// When the viewport height is known and the modal's natural height exceeds it,
// the content is clipped to fit, preserving both the top and bottom borders.
// The row immediately above the bottom border shows an overflow indicator.
func (m Model) View() string {
	rendered, contentWidth := m.render()
	// Clip with border preserved when the modal overflows the viewport.
	if m.height > 0 {
		rendered = clipModalToViewport(rendered, m.height, contentWidth)
	}
	return rendered
}

// render draws the whole modal, however tall, and reports its content width.
// The blocks of the body stand one blank line apart.
func (m Model) render() (string, int) {
	contentWidth := m.contentWidth()

	blocks, _ := m.bodyBlocks(contentWidth)
	body := lipgloss.NewStyle().Padding(1, 1).Render(strings.Join(blocks, "\n\n"))
	rendered := styles.OverlayFrame(styles.OverlayFrameConfig{
		Title:   m.config.Title,
		Content: strings.Split(body, "\n"),
		Width:   contentWidth + 4,
	})

	return rendered, contentWidth
}

// contentWidth is the width of the body. The title stands in the top border
// with a dash and a space on each side, and the body's padding gives the
// border two cells more.
func (m Model) contentWidth() int {
	return max(40, m.config.MinWidth, lipgloss.Width(m.config.Title)+2)
}

// bodyBlocks is the blocks of the body, in order, with the refusal of the
// last submit under the message. The refusal takes maxRefusalLines lines at
// most, and in a short viewport only the lines the other blocks leave free, so
// the buttons are still drawn. Where no line is free it first gives up the
// blank line under it, then takes the place of the message. drawn is false
// when the viewport is too short for the refusal and the buttons both.
func (m Model) bodyBlocks(width int) (blocks []string, drawn bool) {
	message := 0
	if m.config.Message != "" {
		message = 1
		blocks = append(blocks, lipgloss.NewStyle().
			Foreground(styles.TextPrimaryColor).
			Width(width).
			Render(m.config.Message))
	}
	for i, inputCfg := range m.config.Inputs {
		blocks = append(blocks, m.renderInputSection(i, inputCfg.Label, width))
	}
	blocks = append(blocks, m.renderButtons())
	if m.refusal == "" {
		return blocks, true
	}

	free := func(blocks []string) int {
		if m.height <= 0 {
			return maxRefusalLines + 1
		}
		return m.height - verticalMargin - frameLines - lipgloss.Height(strings.Join(blocks, "\n\n"))
	}
	if limit := free(blocks) - 1; limit > 0 { // less the blank line under it
		return slices.Insert(blocks, message, m.refusalLines(width, limit)), true
	}
	if free(blocks) > 0 {
		blocks[message] = m.refusalLines(width, free(blocks)) + "\n" + blocks[message]
		return blocks, true
	}
	if message > 0 {
		if limit := free(blocks[1:]) - 1; limit > 0 {
			blocks[0] = m.refusalLines(width, limit)
			return blocks, true
		}
	}
	return blocks, false
}

// refusalLines is the refusal of the last submit, wrapped at width, in limit
// lines at most and no more than maxRefusalLines. A longer text ends in the
// cut mark.
func (m Model) refusalLines(width, limit int) string {
	limit = min(limit, maxRefusalLines)
	lines := textutil.WrapAtSpaces(m.refusal, width)
	if len(lines) > limit {
		lines = lines[:limit]
		lines[limit-1] = textutil.MarkCut(lines[limit-1], width)
	}
	style := lipgloss.NewStyle().Foreground(styles.ErrorTextColor)
	for i, line := range lines {
		lines[i] = style.Render(line)
	}
	return strings.Join(lines, "\n")
}

// clipModalToViewport clips a rendered modal to fit within viewportHeight rows,
// preserving the top and bottom border lines. When lines are clipped, an
// overflow indicator is inserted on the row immediately above the bottom border.
// A margin of 2 rows is reserved so the modal does not touch the viewport edges.
func clipModalToViewport(rendered string, viewportHeight, contentWidth int) string {
	maxHeight := viewportHeight - verticalMargin
	if maxHeight < 4 {
		// Too small to show anything useful; return as-is.
		return rendered
	}

	lines := strings.Split(rendered, "\n")
	if len(lines) <= maxHeight {
		return rendered
	}

	// lines[0] is the top border, lines[len-1] is the bottom border.
	topBorder := lines[0]
	bottomBorder := lines[len(lines)-1]
	content := lines[1 : len(lines)-1]

	// We need maxHeight lines total: topBorder + (maxHeight-2) content + bottomBorder.
	contentSlots := maxHeight - 2 // rows between top and bottom borders
	if contentSlots < 1 {
		return rendered
	}

	// The indicator takes the place of a content row, so it counts that row
	// among the hidden ones.
	styled := lipgloss.NewStyle().
		Foreground(styles.TextSecondaryColor).
		Width(contentWidth).
		Render(fmt.Sprintf("… %d more lines", len(content)-contentSlots+1))
	// Wrap in side-border characters matching the modal frame.
	borderColor := lipgloss.NewStyle().Foreground(styles.OverlayBorderColor)
	indicator := borderColor.Render("│") + " " + styled + " " + borderColor.Render("│")

	clipped := make([]string, 0, maxHeight)
	clipped = append(clipped, topBorder)
	clipped = append(clipped, content[:contentSlots-1]...)
	clipped = append(clipped, indicator, bottomBorder)
	return strings.Join(clipped, "\n")
}

func (m Model) renderInputSection(index int, label string, width int) string {
	if label == "" {
		label = "Input"
	}
	return styles.FormSection(styles.FormSectionConfig{
		Content:            []string{" " + m.inputs[index].View()},
		Width:              width,
		TopLeft:            label,
		Focused:            m.focusedInput == index,
		FocusedBorderColor: styles.BorderHighlightFocusColor,
	})
}

func (m Model) renderButtons() string {
	onButtons := m.focusedInput == -1

	saveStyle := styles.PrimaryButtonStyle
	if m.config.ConfirmVariant == ButtonDanger {
		saveStyle = styles.DangerButtonStyle
		if onButtons && m.focusedField == FieldSave {
			saveStyle = styles.DangerButtonFocusedStyle
		}
	} else if onButtons && m.focusedField == FieldSave {
		saveStyle = styles.PrimaryButtonFocusedStyle
	}

	saveLabel := m.config.ConfirmText
	if saveLabel == "" {
		if m.hasInputs {
			saveLabel = "Save"
		} else {
			saveLabel = "Confirm"
		}
	}

	cancelStyle := styles.SecondaryButtonStyle
	if onButtons && m.focusedField == FieldCancel {
		cancelStyle = styles.SecondaryButtonFocusedStyle
	}
	cancelLabel := m.config.CancelText
	if cancelLabel == "" {
		cancelLabel = "Cancel"
	}

	return saveStyle.Render(saveLabel) + "  " + cancelStyle.Render(cancelLabel)
}

// Overlay centers the modal over a background.
func (m Model) Overlay(bg string) string {
	return overlay.Place(overlay.Config{
		Width:    m.width,
		Height:   m.height,
		Position: overlay.Center,
		Halo:     true,
	}, m.View(), bg)
}

// SetSize sets the viewport the modal is clipped to and centred in.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// SetRefusal draws why the last submit was refused, wrapped, between the
// message and the inputs, so the field it names is corrected in place; an
// empty text clears it. The caller cleans a text from outside with
// displaytext first.
func (m *Model) SetRefusal(text string) { m.refusal = text }

// RefusalDrawn reports whether the viewport has room for the refusal beside
// the buttons. Where it has none the caller shows the refusal another way.
func (m Model) RefusalDrawn() bool {
	_, drawn := m.bodyBlocks(m.contentWidth())
	return drawn
}

// FocusedInput returns the focused input index; -1 means buttons.
func (m Model) FocusedInput() int { return m.focusedInput }

// FocusedField returns the focused button field.
func (m Model) FocusedField() Field { return m.focusedField }

func newBindings(keys ...string) []key.Binding {
	bindings := make([]key.Binding, 0, len(keys))
	for _, keyName := range keys {
		if keyName == "space" {
			bindings = append(bindings, key.NewBinding(key.WithKeys("space", " ")))
			continue
		}
		bindings = append(bindings, key.NewBinding(key.WithKeys(keyName)))
	}
	return bindings
}
