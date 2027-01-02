import { useMemo, useState } from "react";
import { IconBack, IconClose, IconSync } from "../components/Icons";
import type { Translator } from "../i18n";
import { chatStore, type ChatSnapshot } from "../store/chatStore";
import { CardRenderer } from "../stylepacks/CardRenderer";
import type { DeclarativeCardTemplate } from "../stylepacks/types";

interface CardComposerModalProps {
  snap: ChatSnapshot;
  t: Translator;
}

const FIELD_RE = /\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}/g;

function extractFields(tpl: DeclarativeCardTemplate): string[] {
  const seen = new Set<string>();
  const scan = (str: string | undefined) => {
    if (typeof str !== "string") return;
    let m: RegExpExecArray | null;
    FIELD_RE.lastIndex = 0;
    while ((m = FIELD_RE.exec(str)) !== null) {
      if (m[1]) seen.add(m[1]);
    }
  };
  scan(tpl.title);
  for (const b of tpl.blocks) {
    if (b.type === "text" || b.type === "markdown") scan(b.content);
    if (b.type === "kv") {
      for (const item of b.items) scan(item.value);
    }
    if (b.type === "tags") {
      for (const tag of b.items) scan(tag);
    }
  }
  for (const act of tpl.actions ?? []) {
    scan(act.value);
  }
  return Array.from(seen);
}

function setNestedPath(target: Record<string, unknown>, path: string, value: string) {
  const parts = path.split(".");
  let cur: Record<string, unknown> = target;
  for (let i = 0; i < parts.length - 1; i++) {
    const p = parts[i];
    if (!p || p === "__proto__" || p === "constructor" || p === "prototype") return;
    if (!cur[p] || typeof cur[p] !== "object") cur[p] = {};
    cur = cur[p] as Record<string, unknown>;
  }
  const last = parts[parts.length - 1];
  if (!last || last === "__proto__" || last === "constructor" || last === "prototype") return;
  cur[last] = value;
}

export function CardComposerModal({ snap, t }: CardComposerModalProps) {
  const [query, setQuery] = useState("");
  const [packFilter, setPackFilter] = useState("all");
  const [selectedType, setSelectedType] = useState<string | null>(null);
  const [fieldValues, setFieldValues] = useState<Record<string, string>>({});
  const [fallbackText, setFallbackText] = useState("");
  const [busy, setBusy] = useState(false);

  const templates = useMemo(() => {
    return Object.values(snap.resolvedStyle.cardTemplates).map((tpl) => {
      const src = snap.resolvedStyle.cardSources[tpl.cardType];
      return {
        tpl,
        packId: src?.packId ?? "custom",
        packName: src?.packName ?? "Custom",
      };
    });
  }, [snap.resolvedStyle.cardTemplates, snap.resolvedStyle.cardSources]);

  const packOptions = useMemo(() => {
    const map = new Map<string, string>();
    for (const item of templates) {
      map.set(item.packId, item.packName);
    }
    return Array.from(map.entries()).map(([id, name]) => ({ id, name }));
  }, [templates]);

  const q = query.trim().toLowerCase();
  const showSyncOffer =
    (packFilter === "all" || packFilter === "system") &&
    (!q ||
      t("composer.syncOfferTitle").toLowerCase().includes(q) ||
      t("composer.syncOfferDesc").toLowerCase().includes(q) ||
      "sys.sync_offer".includes(q));

  const filtered = templates.filter(({ tpl, packId, packName }) => {
    if (packFilter !== "all" && packId !== packFilter) return false;
    if (!q) return true;
    return (
      tpl.cardType.toLowerCase().includes(q) ||
      tpl.title.toLowerCase().includes(q) ||
      packName.toLowerCase().includes(q)
    );
  });

  const activeEntry = selectedType
    ? templates.find((x) => x.tpl.cardType === selectedType)
    : undefined;

  const targetName = snap.directedTargetLeaf
    ? snap.leaves.find((l) => l.leafPub === snap.directedTargetLeaf)?.displayName ||
      snap.contacts.find((c) => c.leafPub === snap.directedTargetLeaf)?.displayName ||
      snap.peerNames[snap.directedTargetLeaf] ||
      snap.directedTargetLeaf.slice(0, 8)
    : "";

  const handleIssueSync = async () => {
    setBusy(true);
    try {
      await chatStore.issueSyncOffer(snap.directedTargetLeaf);
      chatStore.setModal(null);
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  if (activeEntry) {
    const fields = extractFields(activeEntry.tpl);
    const dataObj: Record<string, unknown> = {};
    for (const f of fields) {
      setNestedPath(dataObj, f, fieldValues[f] ?? "");
    }
    const handleSend = async () => {
      setBusy(true);
      try {
        await chatStore.sendCustomCard(
          activeEntry.tpl.cardType,
          dataObj,
          fallbackText.trim() || String(dataObj.title ?? activeEntry.tpl.cardType),
        );
        chatStore.setModal(null);
      } catch (err) {
        chatStore.showError(err);
      } finally {
        setBusy(false);
      }
    };

    return (
      <>
        <div className="app-modal-head">
          <div className="app-row" style={{ gap: 8 }}>
            <button type="button" className="rsr-btn app-icon-round" onClick={() => setSelectedType(null)} aria-label={t("common.back")}>
              <IconBack size={16} />
            </button>
            <h2 className="app-modal-title rsr-mono">{activeEntry.tpl.cardType}</h2>
          </div>
          <button type="button" className="rsr-btn app-icon-round" onClick={() => chatStore.setModal(null)} aria-label={t("common.close")}>
            <IconClose size={16} />
          </button>
        </div>

        {targetName && (
          <div className="app-directed-pill">{t("cardModal.whisperHint", { leaf: targetName })}</div>
        )}

        <div className="app-inspector-section">
          <div className="app-inspector-label">{t("cardModal.preview")}</div>
          <CardRenderer
            card={{
              cardType: activeEntry.tpl.cardType,
              version: 1,
              data: dataObj,
              fallbackText: fallbackText || activeEntry.tpl.cardType,
            }}
            templates={snap.resolvedStyle.cardTemplates}
            t={t}
          />
        </div>

        <div className="app-inspector-section">
          {fields.map((f) => (
            <div key={f} className="app-field">
              <label className="app-label rsr-mono">{f}</label>
              <input
                className="app-input"
                value={fieldValues[f] ?? ""}
                onChange={(e) => setFieldValues((prev) => ({ ...prev, [f]: e.target.value }))}
              />
            </div>
          ))}
          <div className="app-field">
            <label className="app-label">{t("cardModal.fallbackText")}</label>
            <input
              className="app-input"
              value={fallbackText}
              onChange={(e) => setFallbackText(e.target.value)}
            />
          </div>
        </div>

        <button type="button" className="rsr-btn rsr-btn-accent app-btn-lg" disabled={busy} onClick={() => void handleSend()}>
          {t("cardModal.sendBtn")}
        </button>
      </>
    );
  }

  return (
    <>
      <div className="app-modal-head">
        <h2 className="app-modal-title">{t("cardModal.title")}</h2>
        <button type="button" className="rsr-btn app-icon-round" onClick={() => chatStore.setModal(null)} aria-label={t("common.close")}>
          <IconClose size={16} />
        </button>
      </div>

      {targetName && (
        <div className="app-directed-pill">{t("cardModal.whisperHint", { leaf: targetName })}</div>
      )}

      <input
        className="app-input"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        placeholder={t("cardModal.search")}
      />

      <div className="app-card-filter-row">
        <button
          type="button"
          className={`app-filter-pill ${packFilter === "all" ? "app-filter-pill-active" : ""}`}
          onClick={() => setPackFilter("all")}
        >
          {t("cardModal.allPacks")}
        </button>
        <button
          type="button"
          className={`app-filter-pill ${packFilter === "system" ? "app-filter-pill-active" : ""}`}
          onClick={() => setPackFilter("system")}
        >
          {t("cardModal.systemPack")}
        </button>
        {packOptions.map((opt) => (
          <button
            key={opt.id}
            type="button"
            className={`app-filter-pill ${packFilter === opt.id ? "app-filter-pill-active" : ""}`}
            onClick={() => setPackFilter(opt.id)}
          >
            {opt.name}
          </button>
        ))}
      </div>

      <div className="app-choice-grid">
        {showSyncOffer && (
          <button
            type="button"
            className="app-choice-card"
            disabled={busy}
            onClick={() => void handleIssueSync()}
          >
            <span className="app-choice-icon">
              <IconSync size={18} />
            </span>
            <span className="app-choice-body">
              <span className="app-choice-title">{t("composer.syncOfferTitle")}</span>
              <span className="app-choice-desc">{t("composer.syncOfferDesc")}</span>
            </span>
            <span className="rsr-badge rsr-mono">sys.sync_offer</span>
          </button>
        )}

        {filtered.map(({ tpl, packName }) => (
          <button
            key={tpl.cardType}
            type="button"
            className="app-choice-card"
            onClick={() => {
              setSelectedType(tpl.cardType);
              setFieldValues({});
              setFallbackText("");
            }}
          >
            <span className="app-choice-body">
              <span className="app-choice-title rsr-mono">{tpl.cardType}</span>
              <span className="app-choice-desc">{packName}</span>
            </span>
            <span className="rsr-badge">{t("common.next")}</span>
          </button>
        ))}

        {!showSyncOffer && filtered.length === 0 && (
          <div className="app-empty-compact">{t("cardModal.empty")}</div>
        )}
        {templates.length === 0 && packFilter !== "system" && (
          <div className="app-muted" style={{ fontSize: 12, padding: "4px 2px" }}>
            {t("cardModal.noCustomHint")}
          </div>
        )}
      </div>
    </>
  );
}
