import { createPrivateKey, createPublicKey, sign, verify } from "node:crypto";

function privateKey(pem: string) {
  // Fixture keys carry a leading comment line; keep only the PEM block.
  const lines = pem.split("\n").filter((l) => !l.startsWith("#"));
  return createPrivateKey(lines.join("\n"));
}

function b64urlToB64(s: string): string {
  return Buffer.from(s, "base64url").toString("base64");
}

export function signBytes(bytes: Uint8Array, privateKeyPem: string): string {
  return sign(null, bytes, privateKey(privateKeyPem)).toString("base64");
}

export function publicKeyRawB64(privateKeyPem: string): string {
  const jwk = createPublicKey(privateKey(privateKeyPem)).export({ format: "jwk" });
  return b64urlToB64(jwk.x as string);
}

export function verifyBytes(bytes: Uint8Array, signatureB64: string, publicKeyRawB64: string): boolean {
  try {
    const x = Buffer.from(publicKeyRawB64, "base64").toString("base64url");
    const key = createPublicKey({ key: { kty: "OKP", crv: "Ed25519", x }, format: "jwk" });
    return verify(null, bytes, key, Buffer.from(signatureB64, "base64"));
  } catch {
    return false;
  }
}
