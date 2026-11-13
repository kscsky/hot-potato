// 无依赖生成托盘/窗口图标 PNG（圆角方块 + 圆点），写入 build/。
import { deflateSync } from "node:zlib";
import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const CRC_TABLE = new Int32Array(256).map((_, n) => {
  let c = n;
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c;
});

function crc32(buf) {
  let c = -1;
  for (let i = 0; i < buf.length; i++) c = CRC_TABLE[(c ^ buf[i]) & 0xff] ^ (c >>> 8);
  return (c ^ -1) >>> 0;
}

function chunk(type, data) {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length);
  const body = Buffer.concat([Buffer.from(type, "ascii"), data]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(body));
  return Buffer.concat([len, body, crc]);
}

function png(size, pixel) {
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // RGBA
  const raw = Buffer.alloc(size * (size * 4 + 1));
  for (let y = 0; y < size; y++) {
    raw[y * (size * 4 + 1)] = 0; // filter: none
    for (let x = 0; x < size; x++) {
      const [r, g, b, a] = pixel(x, y, size);
      const off = y * (size * 4 + 1) + 1 + x * 4;
      raw[off] = r;
      raw[off + 1] = g;
      raw[off + 2] = b;
      raw[off + 3] = a;
    }
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", ihdr),
    chunk("IDAT", deflateSync(raw)),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

// 琥珀色圆角方块 + 深色圆点（土豆）。
function potato(x, y, size) {
  const pad = size * 0.08;
  const radius = size * 0.24;
  const inRoundRect = (px, py) => {
    const x0 = pad, y0 = pad, x1 = size - pad, y1 = size - pad;
    if (px < x0 || px >= x1 || py < y0 || py >= y1) return false;
    const cx = Math.max(x0 + radius, Math.min(px, x1 - radius));
    const cy = Math.max(y0 + radius, Math.min(py, y1 - radius));
    return (px - cx) ** 2 + (py - cy) ** 2 <= radius ** 2;
  };
  if (!inRoundRect(x, y)) return [0, 0, 0, 0];
  const cx = size * 0.5;
  const cy = size * 0.46;
  const dot = size * 0.16;
  if ((x - cx) ** 2 + (y - cy) ** 2 <= dot ** 2) return [26, 18, 5, 255];
  return [245, 158, 11, 255];
}

const outDir = join(dirname(fileURLToPath(import.meta.url)), "..", "build");
mkdirSync(outDir, { recursive: true });
writeFileSync(join(outDir, "tray.png"), png(32, potato));
writeFileSync(join(outDir, "icon.png"), png(256, potato));
console.log("[gen-icon] build/tray.png, build/icon.png");
