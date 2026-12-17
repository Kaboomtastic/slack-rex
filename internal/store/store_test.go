package store

import (
	"path/filepath"
	"testing"
)

func TestStoreInboxSearchAndDrafts(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	if err := st.UpsertWorkspace(Workspace{TeamID: "T1", Name: "Acme", UserID: "U1", UserName: "kevin"}); err != nil {
		t.Fatalf("UpsertWorkspace: %v", err)
	}
	if err := st.UpsertUsers([]User{
		{TeamID: "T1", ID: "U2", Name: "alice", DisplayName: "Alice"},
		{TeamID: "T1", ID: "U3", Name: "bob", RealName: "Bob Smith"},
	}); err != nil {
		t.Fatalf("UpsertUsers: %v", err)
	}
	if err := st.UpsertChannels([]Channel{
		{TeamID: "T1", ID: "D1", Kind: "dm", DMUserID: "U2", UnreadCount: 2, LatestTS: "1700000002.000100"},
		{TeamID: "T1", ID: "C1", Name: "eng", Kind: "channel", UnreadCount: 5, MentionCount: 1, LatestTS: "1700000001.000100"},
		{TeamID: "T1", ID: "C2", Name: "random", Kind: "channel", IsMuted: true, UnreadCount: 9, LatestTS: "1700000003.000100"},
	}); err != nil {
		t.Fatalf("UpsertChannels: %v", err)
	}
	if err := st.UpsertMessage(Message{
		TeamID:    "T1",
		ChannelID: "C1",
		TS:        "1700000001.000100",
		UserID:    "U3",
		Text:      "Hey <@U1> can you review the deployment PR?",
	}); err != nil {
		t.Fatalf("UpsertMessage: %v", err)
	}
	if err := st.UpsertMessage(Message{
		TeamID:    "T1",
		ChannelID: "D1",
		TS:        "1700000002.000100",
		UserID:    "U2",
		Text:      "Quick question about Rex",
	}); err != nil {
		t.Fatalf("UpsertMessage DM: %v", err)
	}

	// Inbox priority: mention (#eng) before DM (@Alice), muted #random excluded
	inbox, err := st.Inbox("T1", false)
	if err != nil {
		t.Fatalf("Inbox: %v", err)
	}
	if len(inbox) != 2 {
		t.Fatalf("expected 2 inbox items, got %d: %+v", len(inbox), inbox)
	}
	if inbox[0].ChannelID != "C1" || inbox[0].Priority != "mention" {
		t.Fatalf("expected C1 mention first, got %+v", inbox[0])
	}
	if inbox[1].ChannelID != "D1" || inbox[1].ChannelName != "@Alice" || inbox[1].Priority != "dm" {
		t.Fatalf("expected D1 @Alice dm second, got %+v", inbox[1])
	}

	// Local FTS5 search
	hits, err := st.SearchLocal("T1", "deployment", 10)
	if err != nil {
		t.Fatalf("SearchLocal: %v", err)
	}
	if len(hits) != 1 || hits[0].AuthorName != "Bob Smith" {
		t.Fatalf("unexpected search hits: %+v", hits)
	}

	// Drafts + channel resolution
	ch, err := st.ResolveChannel("T1", "@alice")
	if err != nil || ch.ID != "D1" {
		t.Fatalf("ResolveChannel @alice: %+v err=%v", ch, err)
	}
	if _, err := st.UpsertDraft(Draft{TeamID: "T1", ChannelID: "D1", Text: "On it!", Source: "agent"}); err != nil {
		t.Fatalf("UpsertDraft: %v", err)
	}
	drafts, err := st.ListDrafts("T1")
	if err != nil || len(drafts) != 1 || drafts[0].Text != "On it!" {
		t.Fatalf("ListDrafts: %+v err=%v", drafts, err)
	}
}

func TestMessageAvatarURLPersistenceAndFallback(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "avatars.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	if err := st.UpsertUsers([]User{
		{TeamID: "T1", ID: "U1", Name: "alice", DisplayName: "Alice", AvatarURL: "https://avatars.slack-edge.com/alice_72.png"},
	}); err != nil {
		t.Fatalf("UpsertUsers: %v", err)
	}

	// Human message inherits users.avatar_url on read.
	if err := st.UpsertMessage(Message{
		TeamID: "T1", ChannelID: "C1", TS: "1700000100.000100",
		UserID: "U1", Text: "hello",
	}); err != nil {
		t.Fatalf("UpsertMessage human: %v", err)
	}
	// Bot/app message keeps its own avatar_url (even across updates with empty avatar_url).
	if err := st.UpsertMessage(Message{
		TeamID: "T1", ChannelID: "C1", TS: "1700000200.000100",
		BotID: "B1", Username: "GitHub", AvatarURL: "https://avatars.slack-edge.com/github_72.png", Text: "PR merged",
	}); err != nil {
		t.Fatalf("UpsertMessage bot: %v", err)
	}
	if err := st.UpsertMessage(Message{
		TeamID: "T1", ChannelID: "C1", TS: "1700000200.000100",
		BotID: "B1", Username: "GitHub", Text: "PR merged (edited)",
	}); err != nil {
		t.Fatalf("UpsertMessage bot update: %v", err)
	}

	msgs, err := st.ListMessages("T1", "C1", 10)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("ListMessages: %+v err=%v", msgs, err)
	}
	if msgs[0].AvatarURL != "https://avatars.slack-edge.com/alice_72.png" {
		t.Fatalf("human message AvatarURL = %q, want alice_72.png", msgs[0].AvatarURL)
	}
	if msgs[1].AvatarURL != "https://avatars.slack-edge.com/github_72.png" {
		t.Fatalf("bot message AvatarURL = %q, want github_72.png", msgs[1].AvatarURL)
	}

	missing, err := st.MissingUserIDs("T1", []string{"U1", "U_EXT1", "U_EXT1", "W_EXT2"})
	if err != nil {
		t.Fatalf("MissingUserIDs: %v", err)
	}
	if len(missing) != 2 || missing[0] != "U_EXT1" || missing[1] != "W_EXT2" {
		t.Fatalf("unexpected MissingUserIDs: %v", missing)
	}
}
