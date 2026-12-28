import { en } from "./en";
import { zhCN, type AdminMessageKey } from "./zh-CN";

export type Locale = "zh-CN" | "en";
export type { AdminMessageKey };

const DICTS: Record<Locale, Record<AdminMessageKey, string>> = {
  "zh-CN": zhCN,
  en,
};

export type AdminTranslator = (key: AdminMessageKey, params?: Record<string, string>) => string;

export function createAdminTranslator(locale: Locale): AdminTranslator {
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