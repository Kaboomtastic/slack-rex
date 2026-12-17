package tui

import (
	"encoding/json"
	"fmt"
	"image"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/kvkenyon/slack-rex/internal/rex"
	"github.com/kvkenyon/slack-rex/internal/store"
)

func TestScrollAndComposerIntegrity(t *testing.T) {
	m := NewModel(Options{SocketPath: "test"})
	m.Update(tea.WindowSizeMsg{Width: 220, Height: 60})
	m.channels = []store.Channel{
		{TeamID: "T1", ID: "C1", DisplayName: "#general", Kind: "channel", UnreadCount: 1},
		{TeamID: "T1", ID: "C2", DisplayName: "#engineering", Kind: "channel", UnreadCount: 2, LastRead: "1797526800.000000"},
	}
	ch := m.channels[1]
	m.activeChan = &ch

	imgBlock := json.RawMessage(`{"type":"image","image_url":"https://example.com/demo.gif","alt_text":"ship it","title":{"type":"plain_text","text":"ship it"}}`)
	richStrike := json.RawMessage(`{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"🖼️ strikethrough ❤️ ⚠️ ","style":{"strike":true}},{"type":"link","url":"https://example.com/pr/42","text":"🖼️ emoji link ❤️"}]},{"type":"rich_text_preformatted","elements":[{"type":"text","text":"build failed: unexpected status from POST request to registry.example.com/token: 429 Too Many Requests: rate limit exceeded for current IP address"}]}]}`)
	linearBlock := json.RawMessage(`{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"attachment_mention","url":"https://linear.app/acme/issue/ENG-101","text":"ENG-101: Launch v2 renderer","product_name":"Linear"},{"type":"text","text":"\nReady for review!"}]}]}`)

	msgs := []store.Message{
		{TS: "1797520001.000100", AuthorName: "Alice", Text: "Old message with ~🖼️ strike~ and <https://example.com|⚠️ warning link>"},
		{TS: "1797526733.268899", AuthorName: "Bob", Blocks: []json.RawMessage{imgBlock}, Reactions: []store.Reaction{{Name: "heart", Count: 1}}},
		{TS: "1797526750.000100", AuthorName: "Carol", Blocks: []json.RawMessage{richStrike}, ReplyCount: 9, ThreadTS: "1797526750.000100"},
		{TS: "1797526780.000100", AuthorName: "Dave", Blocks: []json.RawMessage{linearBlock}},
		{TS: "1797526900.000100", AuthorName: "Eve", Text: "First unread message after divider :rolling_on_the_floor_laughing:"},
		{
			TS:         "1797526950.000100",
			AuthorName: "Eve",
			Text:       "Screenshot of the new layout:",
			Files: []store.FileAttachment{
				{ID: "F1", Name: "screenshot.jpg", Mimetype: "image/jpeg", Filetype: "jpg"},
			},
		},
	}
	for i := 0; i < 30; i++ {
		msgs = append(msgs, store.Message{
			TS:         fmt.Sprintf("1797527%03d.000100", i),
			AuthorName: "CI Bot",
			Text:       "Scroll test message with emoji ❤️ 🖼️ ⚠️ and long token " + strings.Repeat("x", 90),
		})
	}

	m.messages = msgs
	m.msgIdx = len(msgs) - 1
	m.focus = focusTimeline
	m.rebuildSidebarRows()

	dummyImg := image.NewRGBA(image.Rect(0, 0, 200, 160))
	m.inlineImages["F1"] = &inlineImageState{
		key:  "F1",
		img:  dummyImg,
		cols: 20,
		rows: 12,
	}

	verify := func(step string) {
		v := m.View()
		lines := strings.Split(v.Content, "\n")
		if len(lines) != m.height {
			t.Fatalf("%s: len(lines)=%d want %d", step, len(lines), m.height)
		}
		plain := ansi.Strip(v.Content)
		if !strings.Contains(plain, "Message #") {
			t.Fatalf("%s: COMPOSER DISAPPEARED! last 6 lines:\n%s", step, strings.Join(lines[len(lines)-6:], "\n"))
		}
		if c := strings.Count(plain, "New Messages"); c > 1 {
			t.Fatalf("%s: New Messages count=%d", step, c)
		}
		if c := strings.Count(plain, "UNREAD CHANNELS"); c > 1 {
			t.Fatalf("%s: UNREAD CHANNELS count=%d", step, c)
		}
		for li, l := range lines {
			aw := ansi.StringWidth(l)
			pw := ansi.StringWidth(ansi.Strip(l))
			if aw != pw {
				t.Fatalf("%s line %d: grapheme split aw=%d pw=%d raw=%q", step, li, aw, pw, l)
			}
			if aw > m.width {
				t.Fatalf("%s line %d: width %d > %d", step, li, aw, m.width)
			}
		}
		for _, im := range v.Images {
			if im.Clip == nil || im.Clip.Empty() {
				t.Fatalf("%s: inline image missing viewport Clip: %+v", step, im)
			}
		}
	}

	verify("initial")
	// Press 'i' -> insert mode, then 'Esc' -> timeline mode, then mouse wheel up/down.
	m.Update(tea.KeyPressMsg{Code: 'i', Text: "i"})
	verify("after-i")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	verify("after-esc")
	for i := 0; i < 40; i++ {
		m.Update(tea.MouseWheelMsg{X: 100, Y: 30, Button: tea.MouseWheelUp})
		verify("wheel-up")
	}
	for i := 0; i < 40; i++ {
		m.Update(tea.MouseWheelMsg{X: 100, Y: 30, Button: tea.MouseWheelDown})
		verify("wheel-down")
	}
	// Regression: scrolling down past bottom while an older message is selected must NEVER bounce back up!
	m.msgIdx = 2
	m.timelineManualScroll = false
	m.timelineScroll = 0
	_ = m.View()
	prevScroll := 0
	for i := 0; i < 60; i++ {
		m.Update(tea.MouseWheelMsg{X: 100, Y: 30, Button: tea.MouseWheelDown})
		_ = m.View()
		cur := m.timelineScroll
		if cur < 0 {
			cur = m.timelineMaxScroll
		}
		if cur < prevScroll {
			t.Fatalf("scroll wheel bounced backwards at tick %d: cur=%d < prev=%d (max=%d)", i, cur, prevScroll, m.timelineMaxScroll)
		}
		prevScroll = cur
	}
	if m.timelineScroll != -1 {
		t.Fatalf("expected scroll pinned at bottom (-1), got %d", m.timelineScroll)
	}

	for i := 0; i < len(msgs); i++ {
		m.Update(tea.KeyPressMsg{Code: 'k', Text: "k"})
		verify("key-k")
	}
	for i := 0; i < len(msgs); i++ {
		m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
		verify("key-j")
	}
}

func TestRenderIntegrityAcrossSizes(t *testing.T) {
	m := NewModel(Options{SocketPath: "test"})
	m.sidebarShown = true
	m.unreadsOnly = false
	m.channels = []store.Channel{
		{TeamID: "T1", ID: "C1", DisplayName: "#engineering", Kind: "channel", UnreadCount: 3, LastRead: "1797526800.000000"},
		{TeamID: "T1", ID: "C2", DisplayName: "#very-long-muted-channel-name-test", Kind: "channel", IsMuted: true, UnreadCount: 5},
		{TeamID: "T1", ID: "D1", DisplayName: "@Alex 🔋", Kind: "dm", UnreadCount: 1},
	}
	ch := m.channels[0]
	m.activeChan = &ch
	m.rebuildSidebarRows()

	imgBlock := json.RawMessage(`{"type":"image","image_url":"https://example.com/meme.gif","alt_text":"works on my machine","title":{"type":"plain_text","text":"works on my machine"}}`)
	msgs := []store.Message{
		{TS: "1797520001.000100", AuthorName: "Alice", Text: "Old message with ~🖼️ strike~ and <https://example.com|⚠️ warning link>"},
		{TS: "1797526733.268899", AuthorName: "Bob", Blocks: []json.RawMessage{imgBlock}, Reactions: []store.Reaction{{Name: "heart", Count: 1}}},
		{TS: "1797526900.000100", AuthorName: "Carol", Text: "Unread message :rocket:"},
		{
			TS:         "1797526950.000100",
			AuthorName: "Carol",
			Text:       "Attached demo image:",
			Files: []store.FileAttachment{
				{ID: "F1", Name: "demo.png", Mimetype: "image/png", Filetype: "png"},
			},
		},
	}
	for i := 0; i < 12; i++ {
		msgs = append(msgs, store.Message{
			TS:         fmt.Sprintf("1797527%03d.000100", i),
			AuthorName: "Bot",
			Text:       "Message with emoji ❤️ 🖼️ ⚠️ and long token " + strings.Repeat("x", 90),
		})
	}
	m.messages = msgs
	m.inlineImages["F1"] = &inlineImageState{
		key:  "F1",
		img:  image.NewRGBA(image.Rect(0, 0, 200, 120)),
		cols: 20,
		rows: 8,
	}
	m.focus = focusTimeline

	for _, dims := range [][2]int{{240, 70}, {120, 36}, {80, 24}} {
		m.width = dims[0]
		m.height = dims[1]
		m.timelineScroll = -1
		m.timelineManualScroll = false
		order := make([]int, 0, len(msgs)*2)
		for i := len(msgs) - 1; i >= 0; i-- {
			order = append(order, i)
		}
		for i := 0; i < len(msgs); i++ {
			order = append(order, i)
		}
		for _, idx := range order {
			m.msgIdx = idx
			v := m.View()
			lines := strings.Split(v.Content, "\n")
			if len(lines) != m.height {
				t.Fatalf("%dx%d idx=%d: len(lines)=%d, want %d", m.width, m.height, idx, len(lines), m.height)
			}
			strippedAll := ansi.Strip(v.Content)
			if !strings.Contains(strippedAll, "Message #") {
				t.Fatalf("%dx%d idx=%d: composer missing!", m.width, m.height, idx)
			}
			if c := strings.Count(strippedAll, "New Messages"); c > 1 {
				t.Fatalf("%dx%d idx=%d: New Messages appeared %d times", m.width, m.height, idx, c)
			}
			if c := strings.Count(strippedAll, "UNREAD CHANNELS"); c > 1 {
				t.Fatalf("%dx%d idx=%d: UNREAD CHANNELS appeared %d times", m.width, m.height, idx, c)
			}
			for li, l := range lines {
				ansiW := ansi.StringWidth(l)
				plainW := ansi.StringWidth(ansi.Strip(l))
				if ansiW != plainW {
					t.Fatalf("%dx%d idx=%d line=%d: ANSI grapheme split detected! ansiW=%d plainW=%d raw=%q",
						m.width, m.height, idx, li, ansiW, plainW, l)
				}
				if ansiW > m.width {
					t.Fatalf("%dx%d idx=%d line=%d: width=%d > m.width=%d stripped=%q",
						m.width, m.height, idx, li, ansiW, m.width, ansi.Strip(l))
				}
				if li > 0 && li < m.height-2 {
					st := ansi.Strip(l)
					if !strings.HasSuffix(st, "│") {
						t.Fatalf("%dx%d idx=%d line=%d: missing right border! width=%d tail=%q",
							m.width, m.height, idx, li, ansiW, st[max(0, len(st)-20):])
					}
				}
			}
		}
	}
}

func TestTerminalWidthsAndTruncation(t *testing.T) {
	st := defaultStyles()
	hl := rex.Hyperlink("https://example.com/demo.gif", st.renderLink("🖼️ works on my machine", false))
	if w1, w2 := ansi.StringWidth(hl), ansi.StringWidth(ansi.Strip(hl)); w1 != w2 {
		t.Fatalf("renderLink split grapheme cluster: ansiW=%d plainW=%d raw=%q", w1, w2, hl)
	}
	sk := st.renderStrike("🖼️ strike ❤️ ⚠️")
	if w1, w2 := ansi.StringWidth(sk), ansi.StringWidth(ansi.Strip(sk)); w1 != w2 {
		t.Fatalf("renderStrike split grapheme cluster: ansiW=%d plainW=%d raw=%q", w1, w2, sk)
	}
}
