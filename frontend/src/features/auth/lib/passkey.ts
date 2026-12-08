import { useSyncExternalStore } from "react";

/** The server's WebAuthn question: binary fields come as base64url text. */
export type PasskeyOptions = { publicKey: Record<string, unknown> };
type Json = Record<string, unknown>;

export function toBase64url(buf: ArrayBuffer | ArrayBufferView): string {
  const bytes = buf instanceof ArrayBuffer ? new Uint8Array(buf) : new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength);
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export function fromBase64url(text: string): ArrayBuffer {
  const s = text.replace(/-/g, "+").replace(/_/g, "/");
  const bin = atob(s + "=".repeat((4 - (s.length % 4)) % 4));
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out.buffer;
}

const bytes = (v: unknown) => fromBase64url(String(v));
const withIds = (list: unknown) => (Array.isArray(list) ? list.map((c: Json) => ({ ...c, id: bytes(c.id) })) : undefined);

/** The browser's answer as the JSON the server reads (the WebAuthn "toJSON" shape). */
export function credentialJSON(c: PublicKeyCredential): Json {
  const r = c.response as AuthenticatorResponse & Partial<AuthenticatorAttestationResponse & AuthenticatorAssertionResponse>;
  const response: Json = { clientDataJSON: toBase64url(r.clientDataJSON) };
  if (r.attestationObject) {
    response.attestationObject = toBase64url(r.attestationObject);
    response.transports = r.getTransports?.() ?? [];
  } else {
    response.authenticatorData = toBase64url(r.authenticatorData as ArrayBuffer);
    response.signature = toBase64url(r.signature as ArrayBuffer);
    response.userHandle = r.userHandle ? toBase64url(r.userHandle) : null;
  }
  return {
    id: c.id,
    rawId: toBase64url(c.rawId),
    type: c.type,
    response,
    clientExtensionResults: c.getClientExtensionResults(),
    authenticatorAttachment: c.authenticatorAttachment ?? undefined,
  };
}

/** A device check that ended with no answer (the browser gave back nothing). */
const noAnswer = () => new DOMException("No passkey was chosen.", "NotAllowedError");

/** Makes a new passkey on this device (Face ID, Touch ID or a security key) for the server's question. */
export async function createPasskey(options: PasskeyOptions): Promise<Json> {
  const p = options.publicKey;
  const user = p.user as Json;
  const publicKey = { ...p, challenge: bytes(p.challenge), user: { ...user, id: bytes(user.id) }, excludeCredentials: withIds(p.excludeCredentials) };
  const c = await navigator.credentials.create({ publicKey: publicKey as unknown as PublicKeyCredentialCreationOptions });
  if (!c) throw noAnswer();
  return credentialJSON(c as PublicKeyCredential);
}

/** Answers the server's question with a passkey on this device. */
export async function getPasskey(options: PasskeyOptions): Promise<Json> {
  const p = options.publicKey;
  const publicKey = { ...p, challenge: bytes(p.challenge), allowCredentials: withIds(p.allowCredentials) };
  const c = await navigator.credentials.get({ publicKey: publicKey as unknown as PublicKeyCredentialRequestOptions });
  if (!c) throw noAnswer();
  return credentialJSON(c as PublicKeyCredential);
}

/** What the person's device calls its passkey check: Face ID on an iPhone or iPad, Touch ID on a Mac, otherwise a passkey. */
export function passkeyWord(userAgent: string, touchPoints = 0): string {
  // An iPad asks for the desktop site, so it says Macintosh; only its touch screen tells it apart.
  if (/iPhone|iPad/.test(userAgent) || (/Macintosh/.test(userAgent) && touchPoints > 1)) return "Face ID";
  if (/Macintosh/.test(userAgent)) return "Touch ID";
  return "a passkey";
}

/** Plain words for a device check that did not finish, or null when the problem was not the device. */
export function passkeyProblem(e: unknown): string | null {
  if (!(e instanceof DOMException)) return null;
  if (e.name === "NotAllowedError" || e.name === "AbortError") return "That was cancelled or took too long. Please try again.";
  if (e.name === "InvalidStateError") return "This device already has a passkey for Mission Control.";
  if (e.name === "SecurityError") return "Passkeys only work on Mission Control's usual address.";
  return "This device could not use a passkey. Please try again.";
}

export type PasskeyDevice = { supported: boolean; word: string };
let device: PasskeyDevice | undefined;
const noChange = () => () => undefined;
function readDevice(): PasskeyDevice {
  device ??= {
    supported: typeof window.PublicKeyCredential === "function" && typeof navigator.credentials?.create === "function",
    word: passkeyWord(navigator.userAgent, navigator.maxTouchPoints),
  };
  return device;
}

/** Whether this browser can use passkeys, and what to call them here. Null while the page is drawn on the server. */
export function usePasskeyDevice(): PasskeyDevice | null {
  return useSyncExternalStore(noChange, readDevice, () => null);
}
