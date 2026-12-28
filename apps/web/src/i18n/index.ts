import { en } from "./en";
import { zhCN, type MessageKey } from "./zh-CN";

export type Locale = "zh-CN" | "en";
export type { MessageKey };

const DICTS: Record<Locale, Record<MessageKey, string>> = {
  "zh-CN": zhCN,
  en,
};

export type Translator = (key: MessageKey, params?: Record<string, string>) => string;

export function createTranslator(locale: Locale): Translator {
  const dict = DICTS[locale];
  return (key, params) => {
    let text = dict[key];
    if (params) {
      for (const [k, v] of Object.entries(params)) {
        text = text.replaceAll(`{${k}}`, v);
      }
    }
    return text;
  };
}
