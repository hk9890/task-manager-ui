package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/theme"
)

func readAsset(t *testing.T, name string) string {
	t.Helper()
	data, err := staticFiles.ReadFile("static/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestHtmxIsTheFileThatVendorNames(t *testing.T) {
	t.Parallel()

	sum := sha256.Sum256([]byte(readAsset(t, "htmx.min.js")))
	const want = "fd25ba3fe5e44768756f23862a6daa4f928192199a121e825e882e719bc8aabd"
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Errorf("the sha256 of htmx.min.js is %s, want %s", got, want)
	}
	if vendor := readAsset(t, "VENDOR"); !strings.Contains(vendor, want) || !strings.Contains(vendor, "4.0.2") {
		t.Errorf("VENDOR does not name the version and the checksum:\n%s", vendor)
	}
}

// A page loads nothing from the network, and holds nothing that the policy
// blocks.
func TestTheAssetsAreLocalAndNeedNoInlineCode(t *testing.T) {
	t.Parallel()

	remote := regexp.MustCompile(`https?://[^"'\s)]+|["'(]//`)
	inline := regexp.MustCompile(`(?i)\son[a-z]+=|hx-on|js:|javascript:|\sstyle=|<style|<script(?:>| [^>]*>[^<])`)
	for root, files := range map[string]fs.FS{"static": staticFiles, "templates": templateFiles} {
		err := fs.WalkDir(files, root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || strings.HasSuffix(path, "VENDOR") || strings.HasSuffix(path, "LICENSE") {
				return err
			}
			data, err := fs.ReadFile(files, path)
			for _, found := range remote.FindAllString(string(data), -1) {
				if found != "http://www.w3.org/2000/svg" {
					t.Errorf("%s names the remote address %s", path, found)
				}
			}
			if strings.HasSuffix(path, ".html") {
				if found := inline.FindString(string(data)); found != "" {
					t.Errorf("%s holds the inline code %q", path, found)
				}
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Without this configuration htmx swaps an error into the page, and a merge
// closes each fold that the operator opened.
func TestThePageHeadConfiguresHtmx(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	assertHas(t, h.get("/board").Body.String(),
		`<meta name="htmx-config" content='{"noSwap":[204,304,"40x","41x",421,423,424,425,426,428,429,431,451,"5xx"],"morphIgnore":["data-htmx-powered","open"]}'>`,
		`<body hx-headers:inherited='{"X-Store": "`+h.currentStore().number+`"}'>`)
}

func TestHtmxSwapsNoErrorButA422(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	meta := regexp.MustCompile(`"noSwap":(\[[^\]]*\])`).FindStringSubmatch(h.get("/board").Body.String())
	if meta == nil {
		t.Fatal("the page head has no noSwap list")
	}
	var listed []any
	if err := json.Unmarshal([]byte(meta[1]), &listed); err != nil {
		t.Fatal(err)
	}
	noSwap := map[string]bool{}
	for _, entry := range listed {
		noSwap[fmt.Sprint(entry)] = true
	}
	for status := 400; status < 600; status++ {
		if http.StatusText(status) == "" {
			continue
		}
		// htmx looks for the status, then for 40x, then for 4xx.
		code := strconv.Itoa(status)
		kept := noSwap[code] || noSwap[code[:2]+"x"] || noSwap[code[:1]+"xx"]
		if want := status != http.StatusUnprocessableEntity; kept != want {
			t.Errorf("%d: the page keeps its rows: %v, want %v", status, kept, want)
		}
	}
}

func TestOnlyTheFilesOfAPageAreServed(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	for target, want := range map[string]string{
		"/static/app.js": "text/javascript; charset=utf-8", "/static/rules.js": "text/javascript; charset=utf-8", "/static/htmx.min.js": "text/javascript; charset=utf-8",
		"/static/app.css": "text/css; charset=utf-8", "/static/theme.css": "text/css; charset=utf-8", "/static/icon.svg": "image/svg+xml",
	} {
		if w := h.get(target); w.Code != http.StatusOK || w.Header().Get("Content-Type") != want {
			t.Errorf("%s: %d, %s, want %s", target, w.Code, w.Header().Get("Content-Type"), want)
		}
	}
	for _, target := range []string{"/static/", "/static/VENDOR", "/static/nothing.js", "/static/..%2fweb.go"} {
		if w := h.get(target); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", target, w.Code)
		}
	}
}

// app.css holds no colour of its own, and every theme defines every name it
// uses.
func TestEveryColourOfThePageIsInEveryTheme(t *testing.T) {
	t.Parallel()

	css := readAsset(t, "app.css")
	if own := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b[^{]*;|rgba?\(|hsla?\(`).FindString(css); own != "" {
		t.Errorf("app.css holds the colour %q", own)
	}
	blocks := strings.SplitAfter(string(themeCSS), "}\n")
	if len(blocks) != len(theme.Names())+1 {
		t.Fatalf("theme.css has %d blocks, want one for each theme", len(blocks)-1)
	}
	for i, name := range theme.Names() {
		if !strings.HasPrefix(blocks[i], `html[data-theme="`+name+`"] {`) {
			t.Errorf("block %d is not of %s:\n%s", i, name, blocks[i])
		}
		for _, used := range regexp.MustCompile(`var\((--[a-z0-9]+)\)`).FindAllStringSubmatch(css, -1) {
			if !regexp.MustCompile(used[1] + `: #[0-9a-f]{6};`).MatchString(blocks[i]) {
				t.Errorf("%s has no colour %s", name, used[1])
			}
		}
	}
}

// Text on its background meets the 4.5 of WCAG AA in every theme. The pairs are
// what app.css draws, and name each text colour and each background of it.
func TestTextIsReadableInEveryTheme(t *testing.T) {
	t.Parallel()

	css := readAsset(t, "app.css")
	colours := func(property string) []string {
		var names []string
		for _, found := range regexp.MustCompile(`[{; ]`+property+`: var\(--([a-z0-9]+)\)`).FindAllStringSubmatch(css, -1) {
			if !slices.Contains(names, found[1]) {
				names = append(names, found[1])
			}
		}
		slices.Sort(names)
		return names
	}
	if texts := colours("color"); !slices.Equal(texts, []string{"subtext1", "text"}) {
		t.Errorf("app.css draws text in %q, and the pairs below have not all of them", texts)
	}
	if backgrounds := colours("background"); !slices.Equal(backgrounds, []string{"base", "mantle", "surface0"}) {
		t.Errorf("app.css draws the backgrounds %q, and the pairs below have not all of them", backgrounds)
	}

	for _, name := range theme.Names() {
		p := theme.Colours(name)
		for _, pair := range []struct{ what, text, background string }{
			{"the text of the page", p.Text, p.Base}, {"the counts", p.Subtext1, p.Base},
			{"a card", p.Text, p.Mantle}, {"the details of a card", p.Subtext1, p.Mantle},
			{"a tab, a button or a match", p.Text, p.Surface0},
		} {
			if got := contrast(t, pair.text, pair.background); got < 4.5 {
				t.Errorf("%s: %s has the contrast %.1f", name, pair.what, got)
			}
		}
	}
}

func contrast(t *testing.T, a, b string) float64 {
	t.Helper()
	light, dark := luminance(t, a), luminance(t, b)
	if light < dark {
		light, dark = dark, light
	}
	return (light + 0.05) / (dark + 0.05)
}

func luminance(t *testing.T, hexColour string) float64 {
	t.Helper()
	var sum float64
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		channel, err := strconv.ParseUint(hexColour[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		c := float64(channel) / 255
		if c <= 0.04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		sum += weight * c
	}
	return sum
}
