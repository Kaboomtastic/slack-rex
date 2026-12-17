# `slack-rex` Agent Skill

Use `slack-rex` to read unread Slack conversations, summarize noisy channels/threads, and **stage draft replies** for human review inside Rex.

## Safety Rule

- **Never call `slack-rex send` or `slack-rex reply` unless the user explicitly asks you to send immediately.**
- By default, stage suggested replies with `slack-rex draft` so the user can review, edit, and send them via Rex's Command Palette (`Alt+Cmd+S` / `slack_drafts`) or the Slack TUI composer.

## Common Agent Commands

```sh
# 1. Summarize all unread mentions, DMs, and channels with recent context
slack-rex digest --json

# 2. Check prioritized unread inbox
slack-rex inbox --json

# 3. Read a specific channel or thread
slack-rex read '#eng' --limit 40 --json
slack-rex read '#eng' --thread 1700000001.000100 --json

# 4. Search cached history (fast local FTS5) or remote Slack search
slack-rex search "deploy" --json
slack-rex search --remote "incident" --json

# 5. Stage a draft reply for human approval
slack-rex draft '#eng' --thread 1700000001.000100 "Looks good — I'll merge after CI finishes."
slack-rex draft '@alice' "Can we sync at 3pm?"
```
