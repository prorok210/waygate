import { useI18n } from "./context";
import type { Lang } from "./translate";

export function LangSwitcher({
  lang,
  onChange
}: {
  lang: Lang;
  onChange: (lang: Lang) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-segmented" role="group" aria-label={t("common.langSwitcher")}>
      <button
        type="button"
        className={lang === "en" ? "is-active" : ""}
        aria-pressed={lang === "en"}
        onClick={() => onChange("en")}
      >
        EN
      </button>
      <button
        type="button"
        className={lang === "ru" ? "is-active" : ""}
        aria-pressed={lang === "ru"}
        onClick={() => onChange("ru")}
      >
        RU
      </button>
    </div>
  );
}
