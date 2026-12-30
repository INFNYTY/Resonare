# Quick Start (3 Minutes)

Get up and running with Resonare from zero to your first message.

## 1. Choose Your Client Edition

| Edition | Best for | Needs a separate daemon? |
|---|---|---|
| **Desktop All-in-One** (Linux / Windows) | Everyday personal use out of the box | No (embedded Station) |
| **Android APK** | Standalone mobile use | No (embedded Station) |
| **Web Client + Standalone Station Server** | Sharing history across browsers/devices or running bots | Yes (`resonare-leaf`) |
| **Remote Thin Shell (`-tags remote`)** | Using desktop/mobile as a screen for your NAS Station | Yes (connect to existing Station) |

> [!NOTE]
> All v1.0.0 release clients include the official pink + blue style pack (`#FA86C4` + `#87CEEB`), light/dark mode, and bilingual UI (`zh-CN` / `en`). The in-repo `cmd/resonare-tui` is currently an experimental CLI REPL prototype excluded from v1.0.0 release packages and planned for v1.x.

## 2. Get a Relay Invite Code

Relays use limited-use invite codes by default. Request one from your Relay operator:

```text
RSON-INVITE-2:pGFra2ludml0ZV9jb2Rl...
```

To host your own Relay, see [Deploy Relay Server](../deploy/relay-server.md).

## 3. Complete the Two-Step Wizard

1. **Pick a Callsign**: Enter a public name like `Aria` (your first License and Callsign are created automatically). Expand advanced identity options for custom labels, or click **Restore backup** to import an existing `.rsonexp2` file.
2. **Connect to a Relay**: Paste `RSON-INVITE-2:...` and click **Verify &amp; Connect**. The Station Server pins the relay's Ed25519 key first, then redeems the invite.

```mermaid
flowchart LR
  A["1. Pick a Callsign"] --> B["Auto-generate License + Callsign"]
  B --> C["2. Paste RSON-INVITE-2 invite"]
  C --> D["Pin server key → Redeem invite"]
  D --> E["Enter Chat Workspace 🎉"]
```

## 4. Create or Tune Into a Channel

Click **`+`** next to the server switcher on the Chats tab:

- **Open Channel**: Enter a display name; the slug is generated automatically (custom slug optional).
- **Private Channel**: Receive a shareable join token and `rson://ch/...` link after creation.
- **Tune In**: Switch to the Join tab and enter `#slug@host` or `rson://ch/...` (private channels also need the token; broadcast frequencies redirect automatically to the Broadcast tab).

> [!TIP]
> **Personal Broadcasts** are created, subscribed to, filtered, and unsubscribed exclusively on the **Broadcast** tab — keeping the chat channel wizard uncluttered.
