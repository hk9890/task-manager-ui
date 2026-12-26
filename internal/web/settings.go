package web

import (
	"net/http"

	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/theme"
)

var settingsTemplate = pageTemplate("settings.html")

type settingsView struct {
	Path     string
	Settings []settingView
}

type settingView struct {
	// Key is the key of the config file under ui.
	Key    string
	Title  string
	Note   string
	Values []settingValue
}

type settingValue struct {
	Name   string
	Chosen bool
}

// serveSettings shows what the config file holds now: the terminal interface
// and the operator change it too.
func (s *Server) serveSettings(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	services := storeOf(r.Context()).services
	ui, err := services.ReadUIConfig()
	if s.writeReadError(w, r, err, "the config file was not read", "The config file could not be read") {
		return
	}
	s.writePage(w, r, http.StatusOK, settingsTemplate, "Settings", "/settings", settingsView{
		Path: displaytext.OneLine(services.ConfigPath),
		Settings: []settingView{
			newSettingView("theme", "Theme", "", theme.Names(), ui.Theme),
			newSettingView("glyphs", "Glyph set", "For the terminal interface, after its next start.", theme.GlyphSets(), ui.Glyphs),
		},
	})
}

func newSettingView(key, title, note string, names []string, chosen string) settingView {
	view := settingView{Key: key, Title: title, Note: note}
	for _, name := range names {
		view.Values = append(view.Values, settingValue{Name: name, Chosen: name == chosen})
	}
	return view
}

func (s *Server) serveSaveSetting(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	services := storeOf(r.Context()).services
	key, value := r.PostFormValue("key"), r.PostFormValue("value")
	if err := services.WriteUIConfig(key, value); err != nil {
		s.log.Error("failed to change the ui configuration", "path", services.ConfigPath, "error", err.Error())
		s.refuse(w, r, "Config not changed: "+displaytext.OneLine(err.Error()))
		return
	}

	// This lock asks for no store number: the config file has the value now,
	// and it is of every store.
	s.mu.Lock()
	if key == "theme" {
		s.store.services.Config.UI.Theme = value
	}
	// The settings pages wait for this topic, so a glyph set publishes it too,
	// with the theme as it is.
	s.feed.publish(topicTheme, s.store.services.Config.UI.Theme)
	s.mu.Unlock()
	s.notify("Saved: "+key+" "+value, true)
	w.WriteHeader(http.StatusNoContent)
}
