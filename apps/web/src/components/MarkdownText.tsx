import type { ReactNode } from "react";

function renderInline(line: string, keyPrefix: string): ReactNode[] {
  const tokens: ReactNode[] = [];
  const pattern = /(`[^`]+`|\*\*[^*]+\*\*|\*[^*]+\*|~~[^~]+~~|https?:\/\/[^\s)]+|@[a-zA-Z0-9_.\-\u4e00-\u9fa5]+)/g;
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  let idx = 0;

  while ((match = pattern.exec(line)) !== null) {
    if (match.index > lastIndex) {
      tokens.push(line.slice(lastIndex, match.index));
    }
    const raw = match[0];
    const key = `${keyPrefix}-${idx++}`;
    if (raw.startsWith("`") && raw.endsWith("`")) {
      tokens.push(<code key={key}>{raw.slice(1, -1)}</code>);
    } else if (raw.startsWith("**") && raw.endsWith("**")) {
      tokens.push(<strong key={key}>{raw.slice(2, -2)}</strong>);
    } else if (raw.startsWith("*") && raw.endsWith("*")) {
      tokens.push(<em key={key}>{raw.slice(1, -1)}</em>);
    } else if (raw.startsWith("~~") && raw.endsWith("~~")) {
      tokens.push(<del key={key}>{raw.slice(2, -2)}</del>);
    } else if (raw.startsWith("http://") || raw.startsWith("https://")) {
      tokens.push(
        <a key={key} href={raw} target="_blank" rel="noreferrer noopener">
          {raw}
        </a>,
      );
    } else if (raw.startsWith("@")) {
      tokens.push(
        <span key={key} className="app-mention">
          {raw}
        </span>,
      );
    } else {
      tokens.push(raw);
    }
    lastIndex = match.index + raw.length;
  }

  if (lastIndex < line.length) {
    tokens.push(line.slice(lastIndex));
  }
  return tokens;
}

export function MarkdownText({ text }: { text: string }) {
  const blocks: ReactNode[] = [];
  const lines = text.split("\n");
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];
    if (line.startsWith("```")) {
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].startsWith("```")) {
        codeLines.push(lines[i]);
        i++;
      }
      i++;
      blocks.push(
        <pre key={`code-${i}`}>
          <code>{codeLines.join("\n")}</code>
        </pre>,
      );
      continue;
    }

    if (line.startsWith("> ")) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].startsWith("> ")) {
        quoteLines.push(lines[i].slice(2));
        i++;
      }
      blocks.push(
        <blockquote key={`q-${i}`}>
          {quoteLines.map((ql, idx) => (
            <p key={idx}>{renderInline(ql, `ql-${i}-${idx}`)}</p>
          ))}
        </blockquote>,
      );
      continue;
    }

    if (/^[-*]\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^[-*]\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^[-*]\s+/, ""));
        i++;
      }
      blocks.push(
        <ul key={`ul-${i}`}>
          {items.map((it, idx) => (
            <li key={idx}>{renderInline(it, `li-${i}-${idx}`)}</li>
          ))}
        </ul>,
      );
      continue;
    }

    if (line.trim() === "") {
      i++;
      continue;
    }

    const paraLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== "" &&
      !lines[i].startsWith("```") &&
      !lines[i].startsWith("> ") &&
      !/^[-*]\s+/.test(lines[i])
    ) {
      paraLines.push(lines[i]);
      i++;
    }
    blocks.push(
      <p key={`p-${i}`}>
        {paraLines.map((pl, idx) => (
          <span key={idx}>
            {idx > 0 && <br />}
            {renderInline(pl, `pl-${i}-${idx}`)}
          </span>
        ))}
      </p>,
    );
  }

  return <div className="app-md">{blocks}</div>;
}