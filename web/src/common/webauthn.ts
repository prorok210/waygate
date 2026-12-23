export function isWebAuthnSupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential === 'function' &&
    typeof navigator !== 'undefined' &&
    Boolean(navigator.credentials?.create) &&
    Boolean(navigator.credentials?.get)
  );
}

export function isPasskeyCancelledError(err: unknown): boolean {
  if (!err || typeof err !== 'object') return false;
  const name = (err as { name?: unknown }).name;
  return name === 'NotAllowedError' || name === 'AbortError';
}

export function base64UrlToArrayBuffer(input: string): ArrayBuffer {
  const padded = input.replace(/-/g, '+').replace(/_/g, '/');
  const padLen = (4 - (padded.length % 4)) % 4;
  const binary = atob(padded + '='.repeat(padLen));
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes.buffer;
}

export function arrayBufferToBase64Url(buffer: ArrayBuffer | ArrayBufferView): string {
  const bytes =
    buffer instanceof ArrayBuffer
      ? new Uint8Array(buffer)
      : new Uint8Array(buffer.buffer, buffer.byteOffset, buffer.byteLength);
  let binary = '';
  for (const byte of bytes) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
}

function unwrapPublicKey(rawOptions: Record<string, unknown>): Record<string, unknown> {
  const nested = rawOptions.publicKey;
  if (nested && typeof nested === 'object' && !Array.isArray(nested)) {
    return nested as Record<string, unknown>;
  }
  return rawOptions;
}

export function prepareCreationOptions(
  rawOptions: Record<string, unknown>,
): PublicKeyCredentialCreationOptions {
  const pk = unwrapPublicKey(rawOptions);
  const user = (pk.user ?? {}) as Record<string, unknown>;
  const excludeList = Array.isArray(pk.excludeCredentials) ? pk.excludeCredentials : [];
  return {
    ...pk,
    challenge: base64UrlToArrayBuffer(String(pk.challenge ?? '')),
    user: {
      ...user,
      id: base64UrlToArrayBuffer(String(user.id ?? '')),
    },
    excludeCredentials: excludeList.map((entry) => {
      const rec = entry as Record<string, unknown>;
      return {
        ...rec,
        id: base64UrlToArrayBuffer(String(rec.id ?? '')),
      };
    }),
  } as PublicKeyCredentialCreationOptions;
}

export function prepareAssertionOptions(
  rawOptions: Record<string, unknown>,
): PublicKeyCredentialRequestOptions {
  const pk = unwrapPublicKey(rawOptions);
  const allowList = Array.isArray(pk.allowCredentials) ? pk.allowCredentials : undefined;
  return {
    ...pk,
    challenge: base64UrlToArrayBuffer(String(pk.challenge ?? '')),
    allowCredentials: allowList?.map((entry) => {
      const rec = entry as Record<string, unknown>;
      return {
        ...rec,
        id: base64UrlToArrayBuffer(String(rec.id ?? '')),
      };
    }),
  } as PublicKeyCredentialRequestOptions;
}

export function serializeRegistrationCredential(cred: PublicKeyCredential): Record<string, unknown> {
  const response = cred.response as AuthenticatorAttestationResponse;
  const transports = typeof response.getTransports === 'function' ? response.getTransports() : [];
  return {
    id: cred.id,
    rawId: arrayBufferToBase64Url(cred.rawId),
    type: cred.type,
    authenticatorAttachment: cred.authenticatorAttachment ?? undefined,
    response: {
      clientDataJSON: arrayBufferToBase64Url(response.clientDataJSON),
      attestationObject: arrayBufferToBase64Url(response.attestationObject),
      transports,
    },
    clientExtensionResults: cred.getClientExtensionResults(),
  };
}

export function serializeAssertionCredential(cred: PublicKeyCredential): Record<string, unknown> {
  const response = cred.response as AuthenticatorAssertionResponse;
  return {
    id: cred.id,
    rawId: arrayBufferToBase64Url(cred.rawId),
    type: cred.type,
    authenticatorAttachment: cred.authenticatorAttachment ?? undefined,
    response: {
      clientDataJSON: arrayBufferToBase64Url(response.clientDataJSON),
      authenticatorData: arrayBufferToBase64Url(response.authenticatorData),
      signature: arrayBufferToBase64Url(response.signature),
      userHandle: response.userHandle ? arrayBufferToBase64Url(response.userHandle) : undefined,
    },
    clientExtensionResults: cred.getClientExtensionResults(),
  };
}

export async function createPasskeyCredential(
  rawOptions: Record<string, unknown>,
): Promise<Record<string, unknown>> {
  const publicKey = prepareCreationOptions(rawOptions);
  const created = await navigator.credentials.create({ publicKey });
  if (!created || !(created instanceof PublicKeyCredential)) {
    throw new DOMException('Passkey creation returned no credential', 'NotAllowedError');
  }
  return serializeRegistrationCredential(created);
}

export async function getPasskeyAssertion(
  rawOptions: Record<string, unknown>,
): Promise<Record<string, unknown>> {
  const publicKey = prepareAssertionOptions(rawOptions);
  const asserted = await navigator.credentials.get({ publicKey });
  if (!asserted || !(asserted instanceof PublicKeyCredential)) {
    throw new DOMException('Passkey verification returned no credential', 'NotAllowedError');
  }
  return serializeAssertionCredential(asserted);
}
