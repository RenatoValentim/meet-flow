import { createHmac } from "node:crypto";

const base32Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
const stepSeconds = 30;
const digits = 6;

function decodeBase32(secret: string): Buffer {
  const clean = secret.toUpperCase().replace(/=+$/, "");
  let bits = "";
  for (const character of clean) {
    const value = base32Alphabet.indexOf(character);
    if (value < 0) {
      throw new Error("the authenticator secret is not base32");
    }
    bits += value.toString(2).padStart(5, "0");
  }
  const bytes: number[] = [];
  for (let offset = 0; offset + 8 <= bits.length; offset += 8) {
    bytes.push(Number.parseInt(bits.slice(offset, offset + 8), 2));
  }
  return Buffer.from(bytes);
}

/** The time step a TOTP code belongs to. */
export function stepAt(nowMs: number): number {
  return Math.floor(nowMs / 1000 / stepSeconds);
}

/** The RFC 6238 code (HMAC-SHA1, 6 digits, 30 second steps) for a base32 secret at a moment. */
export function totpCode(secret: string, nowMs: number): string {
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(stepAt(nowMs)));
  const hash = createHmac("sha1", decodeBase32(secret)).update(counter).digest();
  const offset = (hash[hash.length - 1] ?? 0) & 0x0f;
  const truncated = hash.readUInt32BE(offset) & 0x7fffffff;
  return String(truncated % 10 ** digits).padStart(digits, "0");
}

export function secretFromAuthenticatorUri(uri: string): string {
  const secret = uri.startsWith("otpauth://") ? new URL(uri).searchParams.get("secret") : null;
  if (secret === null) {
    throw new Error("expected an authenticator URI with a secret");
  }
  return secret;
}
