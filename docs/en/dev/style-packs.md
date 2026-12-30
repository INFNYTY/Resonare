# Style Packs &amp; Custom Cards

Resonare follows one simple rule for customization: **stack what composes cleanly, isolate what must be singular.**

<figure class="rsr-diagram">
  <img src="../../assets/diagrams/en/style-pack-slots.svg" alt="Composable Style Packs: Singular Slots vs Additive Cards" />
  <figcaption>colors, typography, and layout resolve to 1 winning pack per slot; declarative cards stack infinitely</figcaption>
</figure>

## Minimal Manifest (JSON)

Import any style pack JSON directly under **Me → Style Packs**:

```json
{
  "id": "community.neon.radio",
  "name": "Neon Radio Theme",
  "version": "1.0.0",
  "description": "High-contrast night flight theme + release note card",
  "singular": {
    "colors": {
      "light": {
        "--rsr-brand-pink": "#fa86c4",
        "--rsr-brand-blue": "#87ceeb"
      },
      "dark": {
        "--rsr-bg-canvas": "#0b1019",
        "--rsr-bg-sidebar": "#101724",
        "--rsr-brand-pink": "#fa86c4",
        "--rsr-brand-blue": "#87ceeb"
      }
    },
    "layout": {
      "--rsr-radius-bubble": "14px",
      "--rsr-radius-card": "14px"
    },
    "typography": {
      "--rsr-font-mono": "ui-monospace, 'JetBrains Mono', monospace"
    }
  },
  "cards": [
    {
      "cardType": "bot.release_note.v1",
      "title": "Release · {{version}}",
      "accent": "brand",
      "blocks": [
        { "type": "markdown", "content": "{{summary}}" },
        {
          "type": "kv",
          "items": [
            { "label": "Platform", "value": "{{platform}}" },
            { "label": "Status", "value": "{{status}}" }
          ]
        },
        { "type": "divider" },
        { "type": "tags", "items": ["{{channel}}", "{{version}}"] }
      ],
      "actions": [
        { "label": "Copy Version", "kind": "copy", "value": "{{version}}" },
        { "label": "Trigger Sync", "kind": "send_command", "value": "!sync" }
      ]
    }
  ]
}
```

## Singular Slot Allowlists

Only allowlisted `--rsr-*` variables are applied so third-party packs can never break layout or hide controls:

- **`colors`**: `--rsr-bg-canvas`, `--rsr-bg-rail`, `--rsr-bg-sidebar`, `--rsr-bg-surface`, `--rsr-bg-elevated`, `--rsr-bubble-peer`, `--rsr-bubble-self`, `--rsr-border-subtle`, `--rsr-border-strong`, `--rsr-text-primary`, `--rsr-text-secondary`, `--rsr-text-muted`, `--rsr-brand-pink`, `--rsr-brand-blue`, `--rsr-brand-ink`, `--rsr-brand-soft-pink`, `--rsr-brand-soft-blue`, `--rsr-brand-grad`
- **`typography`**: `--rsr-font-sans`, `--rsr-font-mono`
- **`layout`**: `--rsr-radius-bubble`, `--rsr-radius-bubble-tail`, `--rsr-radius-card`, `--rsr-radius-panel`, `--rsr-radius-ctrl`, `--rsr-radius-pill`

## Declarative Card Sandbox

To eliminate XSS, cards disallow raw HTML/JS and support 5 safe block types:

| Block `type` | Fields | Rendering |
|---|---|---|
| `text` | `content` | Plain text paragraph |
| `markdown` | `content` | Controlled safe Markdown |
| `kv` | `items: [{ label, value }]` | Two-column key-value list |
| `tags` | `items: string[]` | Pill tag row |
| `divider` | none | Thin horizontal rule |

Button `actions` support `kind: "copy"` and `kind: "send_command"`. Any `{{field}}` placeholders in an enabled pack **automatically appear in the `+ → Send Card…` Card Composer** with live preview.
