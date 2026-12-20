import QRCode from "qrcode";
import { useMemo } from "react";

const quietZone = 4;

/** Draws the text as an inline SVG QR code, so the page needs no image source beyond itself. */
export function QrCode({ text, label }: { text: string; label: string }) {
  const cells = useMemo(() => {
    const { modules } = QRCode.create(text, { errorCorrectionLevel: "M" });
    const dark: string[] = [];
    for (let row = 0; row < modules.size; row += 1) {
      for (let column = 0; column < modules.size; column += 1) {
        if (modules.get(column, row) !== 0) {
          dark.push(`M${column + quietZone} ${row + quietZone}h1v1h-1z`);
        }
      }
    }
    return { size: modules.size + quietZone * 2, path: dark.join("") };
  }, [text]);

  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${cells.size} ${cells.size}`}
      style={{ width: "100%", maxWidth: 240, display: "block", margin: "0 auto", background: "#fff" }}
      shapeRendering="crispEdges"
    >
      <path d={cells.path} fill="#000" />
    </svg>
  );
}
