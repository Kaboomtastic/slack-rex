package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/kvkenyon/slack-rex/internal/store"
)

func TestRenderSlackBlockKitAndAttachments(t *testing.T) {
	st := defaultStyles()
	users := map[string]store.User{
		"U1": {ID: "U1", Name: "alice", DisplayName: "Alice"},
	}

	msg := store.Message{
		Blocks: []json.RawMessage{
			json.RawMessage(`{"type":"header","text":{"type":"plain_text","text":"Deploy Report :rocket:"}}`),
			json.RawMessage(`{"type":"rich_text","elements":[
				{"type":"rich_text_section","elements":[
					{"type":"text","text":"Shipped by "},
					{"type":"user","user_id":"U1"},
					{"type":"text","text":" "},
					{"type":"emoji","name":"white_check_mark"}
				]},
				{"type":"rich_text_list","style":"bullet","elements":[
					{"type":"rich_text_section","elements":[{"type":"text","text":"Fixed cache invalidation"}]},
					{"type":"rich_text_section","elements":[{"type":"text","text":"Added tests","style":{"bold":true}}]}
				]}
			]}`),
			json.RawMessage(`{"type":"context","elements":[{"type":"mrkdwn","text":"acme/backend"}]}`),
			json.RawMessage(`{"type":"actions","elements":[{"type":"button","text":{"type":"plain_text","text":"View PR"},"url":"https://github.com/acme/backend/pull/42","style":"primary"}]}`),
		},
		Attachments: []store.Attachment{
			{
				Color:     "36a64f",
				Pretext:   "Pull request merged by alice",
				Title:     "#42 feat: add real-time search",
				TitleLink: "https://github.com/acme/backend/pull/42",
				Fields: []store.AttachmentField{
					{Title: "Repo", Value: "backend", Short: true},
					{Title: "Status", Value: "Merged", Short: true},
				},
				Footer: "GitHub",
			},
		},
	}

	out := ansi.Strip(RenderSlackMessage(msg, users, nil, &st, 72))
	for _, want := range []string{
		"Deploy Report 🚀",
		"@Alice",
		"✅",
		"• Fixed cache invalidation",
		"• Added tests",
		"acme/backend",
		"[ View PR ]",
		"Pull request merged by alice",
		"#42 feat: add real-time search",
		"Repo",
		"Merged",
		"GitHub",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in rendered output:\n%s", want, out)
		}
	}
}

func TestRenderAttachmentMentionInRichText(t *testing.T) {
	st := defaultStyles()
	msg := store.Message{
		Blocks: []json.RawMessage{
			json.RawMessage(`{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"attachment_mention","url":"https://linear.app/acme/issue/ENG-42","text":"ENG-42: Improve search latency","product_name":"Linear"},{"type":"text","text":"\nAre the pending steps"}]}]}`),
		},
	}
	raw := RenderSlackMessage(msg, nil, nil, &st, 80)
	out := ansi.Strip(raw)
	if !strings.Contains(out, "[Linear] ENG-42: Improve search latency") || !strings.Contains(out, "Are the pending steps") {
		t.Fatalf("attachment_mention not rendered cleanly:\n%s", out)
	}
	if !strings.Contains(raw, "https://linear.app/acme/issue/ENG-42") {
		t.Fatalf("expected OSC 8 hyperlink URL in raw output: %q", raw)
	}
}
