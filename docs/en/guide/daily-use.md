# Daily Use &amp; Radio UX

Resonare keeps the chat workspace calm and focused with top-aligned avatars, light/dark themes, and subtle thin scrollbars.

## Main Chat &amp; Multi-Callsign Channels

Switch your active speaking callsign anytime using the pill picker left of the composer — multiple callsigns can participate in the exact same channel while appearing as separate people to peers.

<figure class="rsr-shot">
  <img src="../../assets/screenshots/desktop-chat-light.png" alt="Resonare desktop light mode chat" />
  <figcaption>Light mode chat: Markdown, quoted replies, multiple callsigns, channel whispers, and a declarative deploy card</figcaption>
</figure>

### Clear Unread Indicators

- **Left rail relay badge**: Total unread messages across that relay.
- **Filter pills (All / Channels / Direct)**: Per-group unread counts.
- **Conversation rows**: Bold unread titles with `[Whisper]` / `[Mention]` tags when directed at you.
- **Scrolled-up history**: Incoming messages surface a **`↓ N new`** jump pill instead of hijacking scroll.
- **Browser tab title**: Updates to `(N) Resonare`.

### Dismissible Notice Stack

Transient info and error cards appear at **bottom-right (desktop) / top-center (mobile)**: hover pauses auto-dismiss, errors stay visible until dismissed, raw technical details are collapsible, and retry actions are offered when applicable.

## Channel &amp; Security Inspector (Large-Channel Ready)

Click **`i`** in the channel header to open the overlay drawer (animated without squeezing the left rail). It splits into two tabs:

- **Overview &amp; Security**: Encryption status, relay visibility, key pin, buffer retention, **Pull Relay Buffer**, JSON/Markdown archive export, and a 6-avatar member preview.
- **Members (N)**: Searchable, role-sorted (`owner → admin → member`), paginated 30 per page. Click any member for quick whisper, QSL card, or role actions.

<figure class="rsr-shot">
  <img src="../../assets/screenshots/desktop-chat-dark.png" alt="Dark mode with overlay inspector drawer" />
  <figcaption>Dark mode: overlay Channel &amp; Security Inspector keeping history sync and technical details out of the main feed</figcaption>
</figure>

## Trimmed `+` Menu &amp; Scalable Card Composer

Buffer sync lives inside the inspector, leaving **`+`** with just three sending actions:

1. **Send Image** (automatically E2EE in Direct Chats).
2. **Send My QSL Card**.
3. **Send Card…** — opens the searchable, pack-filterable **Card Composer** with built-in `sys.sync_offer` and live previews for any enabled style pack template.

<figure class="rsr-shot">
  <img src="../../assets/screenshots/card-composer.png" alt="Card Composer modal with live preview" />
  <figcaption>Card Composer: auto-generates forms and live previews for declarative templates</figcaption>
</figure>

## Personal Broadcasts (Unified Create &amp; Manage)

Switch to the **Broadcast** tab to manage personal broadcasts in one place (excluded from the chat `+` creation wizard):

- **Filter pills &amp; accurate ownership**: Filter by `All`, `Mine`, or individual broadcast channels. Ownership uses the persistent `ownerLeaf` field, never mixing subscribed feeds into your posting selector.
- **Start / Subscribe / Unsubscribe**: Open **Manage** to view **My Broadcasts** vs **Subscribed Broadcasts**, copy frequencies, refresh/sync, or **Unsubscribe** in one click.

<figure class="rsr-shot">
  <img src="../../assets/screenshots/broadcast-feed.png" alt="Personal broadcast feed with filter pills" />
  <figcaption>Personal Broadcast feed: All / Mine / per-frequency filter pills and inline comments</figcaption>
</figure>

<figure class="rsr-shot">
  <img src="../../assets/screenshots/broadcast-manage.png" alt="Broadcast management modal" />
  <figcaption>Broadcast Management modal: separates My Broadcasts from Subscribed Broadcasts with one-click Unsubscribe</figcaption>
</figure>

## Responsive Mobile Layout

Narrow viewports switch automatically to single-column navigation with a bottom tab bar and bottom-sheet drawers.

<figure class="rsr-shot rsr-shot-mobile">
  <img src="../../assets/screenshots/mobile-chat.png" alt="Mobile chat layout" />
  <figcaption>Mobile 390×844 light mode: comfortable single-hand composer and card rendering</figcaption>
</figure>
