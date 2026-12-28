import { Component, type ReactNode } from "react";
import { MarkdownText } from "../components/MarkdownText";
import type { Translator } from "../i18n";
import type { CardView } from "../store/chatStore";
import type { DeclarativeCardTemplate } from "./types";

const BLOCKED_KEYS = new Set(["__proto__", "constructor", "prototype"]);

function lookupPath(data: Record<string, unknown>, path: string): unknown {
  const parts = path.split(".");
  let cur: unknown = data;
  for (const part of parts) {
    if (!part || BLOCKED_KEYS.has(part) || !cur || typeof cur !== "object") {
      return undefined;
    }
    if (!Object.prototype.hasOwnProperty.call(cur, part)) {
      return undefined;
    }
    cur = (cur as Record<string, unknown>)[part];
  }
  return cur;
}

function interpolate(template: string, data: Record<string, unknown> | undefined): string {
  if (typeof template !== "string") return "";
  if (!data) return template;
  return template.replace(/\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}/g, (_m, key: string) => {
    const val = lookupPath(data, key);
    if (val === undefined || val === null) return "";
    return typeof val === "string" || typeof val === "number" || typeof val === "boolean"
      ? String(val)
      : JSON.stringify(val);
  });
}

function accentClass(accent?: DeclarativeCardTemplate["accent"]): string {
  if (accent === "pink") return "app-card-accent app-card-accent-pink";
  if (accent === "blue") return "app-card-accent app-card-accent-blue";
  if (accent === "danger") return "app-card-accent app-card-accent-danger";
  return "app-card-accent";
}

interface BoundaryProps {
  fallbackTitle: string;
  fallbackText: string;
  cardType: string;
  children: ReactNode;
}

interface BoundaryState {
  failed: boolean;
}

class CardErrorBoundary extends Component<BoundaryProps, BoundaryState> {
  state: BoundaryState = { failed: false };

  static getDerivedStateFromError(): BoundaryState {
    return { failed: true };
  }

  render() {
    if (this.state.failed) {
      return (
        <div className="app-card">
          <div className="app-card-accent" />
          <div className="app-card-head">
            <span className="app-card-title">{this.props.fallbackTitle}</span>
            <span className="app-card-type">{this.props.cardType}</span>
          </div>
          <div className="app-card-body">
            <div>{this.props.fallbackText}</div>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}

interface CardRendererProps {
  card: CardView;
  templates: Record<string, DeclarativeCardTemplate>;
  t: Translator;
  onAcceptSync?: (offerHex: string) => void;
  onSaveContact?: (cardText: string) => void;
  onStartDM?: (leafPub: string) => void;
  onSendCommand?: (text: string) => void;
  onCopy?: (text: string) => void;
}

function CardRendererInner({
  card,
  templates,
  t,
  onAcceptSync,
  onSaveContact,
  onStartDM,
  onSendCommand,
  onCopy,
}: CardRendererProps) {
  const data = card.data && typeof card.data === "object" ? card.data : {};

  if (card.cardType === "sys.sync_offer") {
    const offerHex = typeof data.offer === "string" ? data.offer : "";
    const fromSeq = data.from !== undefined ? String(data.from) : "0";
    const toSeq = data.to !== undefined ? String(data.to) : "0";
    return (
      <div className="app-card">
        <div className="app-card-accent" />
        <div className="app-card-head">
          <span className="app-card-title">{t("wb.msg.syncTitle")}</span>
          <span className="app-card-type">{card.cardType}</span>
        </div>
        <div className="app-card-body">
          <div>{t("wb.msg.syncDesc")}</div>
          <div className="app-card-kv">
            <span className="app-card-kv-k">{t("wb.msg.syncRange")}</span>
            <span className="app-card-kv-v rsr-mono">#{fromSeq} – #{toSeq}</span>
          </div>
        </div>
        {offerHex && onAcceptSync && (
          <div className="app-card-foot">
            <button
              type="button"
              className="rsr-btn rsr-btn-accent app-btn-sm"
              onClick={(e) => {
                e.stopPropagation();
                onAcceptSync(offerHex);
              }}
            >
              {t("chat.acceptSync")}
            </button>
          </div>
        )}
      </div>
    );
  }

  if (card.cardType === "sys.contact_card") {
    const cardText = typeof data.card === "string" ? data.card : "";
    const displayName = typeof data.displayName === "string" ? data.displayName : t("chat.cardFallback");
    const leafPub = typeof data.leafPub === "string" ? data.leafPub : "";
    return (
      <div className="app-card">
        <div className="app-card-accent app-card-accent-pink" />
        <div className="app-card-head">
          <span className="app-card-title">{displayName}</span>
          <span className="app-card-type">{card.cardType}</span>
        </div>
        <div className="app-card-body">
          <div>{card.fallbackText || t("wb.msg.contactDesc")}</div>
        </div>
        <div className="app-card-foot">
          {cardText && onSaveContact && (
            <button
              type="button"
              className="rsr-btn app-btn-sm"
              onClick={(e) => {
                e.stopPropagation();
                onSaveContact(cardText);
              }}
            >
              {t("chat.saveContact")}
            </button>
          )}
          {leafPub && onStartDM && (
            <button
              type="button"
              className="rsr-btn rsr-btn-accent app-btn-sm"
              onClick={(e) => {
                e.stopPropagation();
                onStartDM(leafPub);
              }}
            >
              {t("chat.startDM")}
            </button>
          )}
        </div>
      </div>
    );
  }

  const tpl = templates[card.cardType];
  if (!tpl || !Array.isArray(tpl.blocks)) {
    return (
      <div className="app-card">
        <div className="app-card-accent" />
        <div className="app-card-head">
          <span className="app-card-title">{t("chat.cardFallback")}</span>
          <span className="app-card-type">{card.cardType}</span>
        </div>
        <div className="app-card-body">
          <div>{card.fallbackText}</div>
        </div>
      </div>
    );
  }

  return (
    <div className="app-card">
      <div className={accentClass(tpl.accent)} />
      <div className="app-card-head">
        <span className="app-card-title">{interpolate(tpl.title, data) || card.fallbackText}</span>
        <span className="app-card-type">{card.cardType}</span>
      </div>
      <div className="app-card-body">
        {tpl.blocks.map((block, idx) => {
          if (!block || typeof block !== "object") return null;
          if (block.type === "divider") {
            return <hr key={idx} className="app-card-divider" />;
          }
          if (block.type === "text") {
            const text = interpolate(block.content, data);
            return text ? <div key={idx}>{text}</div> : null;
          }
          if (block.type === "markdown") {
            const text = interpolate(block.content, data);
            return text ? <MarkdownText key={idx} text={text} /> : null;
          }
          if (block.type === "kv" && Array.isArray(block.items)) {
            return (
              <div key={idx} className="app-card-kv-list">
                {block.items.map((item, kIdx) => {
                  const value = interpolate(item.value, data);
                  if (!value) return null;
                  return (
                    <div key={kIdx} className="app-card-kv">
                      <span className="app-card-kv-k">{item.label}</span>
                      <span className="app-card-kv-v">{value}</span>
                    </div>
                  );
                })}
              </div>
            );
          }
          if (block.type === "tags" && Array.isArray(block.items)) {
            return (
              <div key={idx} className="app-card-tags">
                {block.items.map((tag, tIdx) => (
                  <span key={tIdx} className="rsr-badge">{interpolate(tag, data)}</span>
                ))}
              </div>
            );
          }
          return null;
        })}
      </div>
      {Array.isArray(tpl.actions) && tpl.actions.length > 0 && (
        <div className="app-card-foot">
          {tpl.actions.map((act, idx) => {
            const val = interpolate(act.value, data);
            return (
              <button
                key={idx}
                type="button"
                className="rsr-btn app-btn-sm"
                onClick={(e) => {
                  e.stopPropagation();
                  if (act.kind === "copy" && onCopy) {
                    onCopy(val);
                  } else if (act.kind === "send_command" && onSendCommand) {
                    onSendCommand(val);
                  }
                }}
              >
                {act.label}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

export function CardRenderer(props: CardRendererProps) {
  return (
    <CardErrorBoundary
      fallbackTitle={props.t("chat.cardFallback")}
      fallbackText={props.card.fallbackText}
      cardType={props.card.cardType}
    >
      <CardRendererInner {...props} />
    </CardErrorBoundary>
  );
}