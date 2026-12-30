# Trust Model &amp; Security Invariants

Resonare aims for **honest clarity on who can see what, what cryptography guarantees, and what remains a gentleman's agreement.**

## Dual-Layer Identity: License &amp; Callsign

<figure class="rsr-diagram">
  <img src="../../assets/diagrams/en/dual-identity-trust.svg" alt="Dual-Layer Identity & Anti-Correlation Boundary" />
  <figcaption>Licenses handle internal accountability while Callsigns handle public social presence behind a privacy isolation wall</figcaption>
</figure>

| Layer | Name | Cryptography | Visibility | Purpose |
|---|---|---|---|---|
| **Internal anchor** | **License (Root)** | Ed25519 master keypair (Root CA-like) | Your Station Server + connected Relays | Invite binding, callsign issuance, quotas, bans |
| **Public identity** | **Callsign (Leaf)** | Ed25519 signing + X25519 agreement keys | Channel peers, contacts, and Relays | Joining channels, messaging, broadcasts, QSL cards, DMs |

### Shadow Freeze Anti-Correlation Bans

Suppose you have two callsigns in the same channel: `Aria` and `Echo`. If `Echo` gets banned and the relay immediately broadcasts "Aria left the channel", **everyone learns they share the same owner**.

Resonare prevents this with **Shadow Freeze**:

1. Banning `Echo` triggers a **root-level ban** behind the scenes so abusers cannot evade bans with fresh callsigns.
2. Sibling callsign `Aria` is **silently frozen** instead of being broadcast-kicked.
3. **Privilege immunity**: Lower-privileged admins cannot indirectly ban a higher-privileged root identity (such as the channel owner).

### Mute vs Opaque Block

- **Mute (local, per-callsign)**: Filters whispers from a single callsign locally without affecting others.
- **Block (relay, root-level)**: Blocks future DM requests from the peer's root identity while **never revealing which callsigns were silently rejected**, preventing correlation probing.

## Verify Server First, Redeem Invite Second

On first connection, the Station Server enforces **TOFU (Trust On First Use)** public-key pinning:

```mermaid
sequenceDiagram
  participant S as Station Server
  participant R as Relay Server
  Note over S: Decode RSON-INVITE-2:...<br/>Extract expected ServerPub & AddressHint
  S->>R: Open WSS handshake
  R-->>S: ServerHello + signed Challenge + signed ServerPolicy
  Note over S: Verify ServerPub matches invite & pin<br/>Verify Challenge & Policy signatures
  S->>R: Sign Challenge with License & submit invite token
  R-->>S: Invite redeemed, session active
```

If the relay's key ever changes unexpectedly later, the Station Server refuses to connect (`leaf: server public key mismatch`).

## Direct Message E2EE &amp; No Silent Downgrade

- **Primitives**: X25519 key agreement with **XChaCha20-Poly1305** message and media encryption (each attachment gets a random `fileKey` inside the encrypted payload).
- **Anti-probe lifecycle**: `pending` → `active` / `rejected` / `expired` / `destroyed`, supporting **silent reject** (delayed expiry) so initiators cannot probe presence.
- **Signed policy honesty**: If a relay operator disables `dm_e2ee` in the signed `ServerPolicy`, **clients never silently downgrade to plaintext**. A prominent banner requires explicit user opt-in before sending unencrypted messages.

## Honest Security Boundaries

To evaluate PII risk accurately, keep these boundaries in mind:

1. **Open channels, private channels, and personal broadcasts are not E2EE by default**: Relays can read plaintext for buffering and operator compliance. Use **Direct Chats (DM)** for end-to-end confidentiality.
2. **Retraction is a gentleman's agreement**: Relays purge buffered copies and broadcast retract notices, and compliant clients hide the text, but decentralized local retention cannot forcibly erase copies already stored by peers.
3. **Bot declaration is a convention**: Relays may ask bots to declare themselves via `requireBotDeclaration`, but cryptography cannot prove whether a key is driven by a human or a script.
4. **Opaque Payload Signing**: Every `SignedObject` signs the sender's raw encoded bytes, so **no relay or sync peer** can tamper with history without invalidating its signature.

::: tip Progressive Disclosure
Main chat views stay uncluttered by default. Open the **`i`** drawer (**Channel &amp; Security Details**) whenever you want to audit encryption mode, relay visibility, key pin, or buffer retention.
:::
