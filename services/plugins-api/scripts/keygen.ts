import { generateKeyPairSync } from "node:crypto";

const { publicKey, privateKey } = generateKeyPairSync("ed25519");
process.stdout.write(privateKey.export({ type: "pkcs8", format: "pem" }));
const x = publicKey.export({ format: "jwk" }).x as string;
process.stderr.write(`public key: ${Buffer.from(x, "base64url").toString("base64")}\n`);
