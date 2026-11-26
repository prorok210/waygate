import { useI18n } from "../i18n";
import { toSafeSvgDataUri } from "../utils/format";

interface SafeQrImageProps {
  qrSvg?: string | null;
  alt?: string;
}

export function SafeQrImage({ qrSvg, alt }: SafeQrImageProps) {
  const { t } = useI18n();
  const safeUri = toSafeSvgDataUri(qrSvg);
  if (!safeUri) {
    return (
      <div className="wg-empty" role="status">
        {t("users.subQrUnavailable")}
      </div>
    );
  }
  return (
    <div className="wg-qr-box">
      <img className="wg-qr-img" src={safeUri} alt={alt ?? "QR"} />
    </div>
  );
}
