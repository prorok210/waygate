import { toSafeSvgDataUri } from "../utils/format";

interface SafeQrImageProps {
  qrSvg?: string | null;
  alt?: string;
}

export function SafeQrImage({ qrSvg, alt = "Subscription QR code" }: SafeQrImageProps) {
  const safeUri = toSafeSvgDataUri(qrSvg);
  if (!safeUri) {
    return (
      <div className="wg-empty" role="status">
        QR-код недоступен или отклонён проверкой безопасности SVG.
      </div>
    );
  }
  return (
    <div className="wg-qr-box">
      <img className="wg-qr-img" src={safeUri} alt={alt} />
    </div>
  );
}
