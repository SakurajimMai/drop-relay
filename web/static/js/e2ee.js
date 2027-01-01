// DropRelay Zero-Knowledge End-to-End Encryption Engine (ViE2EE)
// Standard NIST SP 800-38D AES-256-GCM:
// - Uses hardware-accelerated WebCrypto (crypto.subtle) on HTTPS / localhost
// - Seamlessly falls back to bit-identical pure-JS AES-256-GCM on plain-HTTP LAN/IP deployments
// - Decryption key lives strictly in the URL #key=... fragment and NEVER leaves the browser.
(function (root) {
  'use strict';

  const FILE_MAGIC_STR = 'DRE2EE01';
  const FILE_MAGIC = new Uint8Array([0x44, 0x52, 0x45, 0x32, 0x45, 0x45, 0x30, 0x31]);
  const FILE_HEADER_BYTES = 32;
  const PLAIN_SEG_BYTES = 4 * 1024 * 1024; // 4 MiB per AEAD segment
  const GCM_TAG_BYTES = 16;
  const GCM_IV_BYTES = 12;
  const ENC_SEG_BYTES = PLAIN_SEG_BYTES + GCM_TAG_BYTES;

  const AAD_META = new TextEncoder().encode('DRE2EE01:META');
  const AAD_TXT = new TextEncoder().encode('DRE2EE01:TXT');

  function getCryptoObj() {
    if (typeof window !== 'undefined' && window.crypto) return window.crypto;
    if (typeof globalThis !== 'undefined' && globalThis.crypto) return globalThis.crypto;
    return null;
  }

  function hasNativeSubtle() {
    const c = getCryptoObj();
    return Boolean(c && c.subtle && typeof c.subtle.encrypt === 'function' && typeof c.subtle.decrypt === 'function');
  }

  function randomBytes(len) {
    const out = new Uint8Array(len);
    const c = getCryptoObj();
    if (!c || typeof c.getRandomValues !== 'function') {
      throw new Error('当前浏览器环境不支持安全随机数生成器 (CSPRNG)');
    }
    c.getRandomValues(out);
    return out;
  }

  function bytesToBase64Url(bytes) {
    const u8 = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
    let bin = '';
    const step = 0x8000;
    for (let i = 0; i < u8.length; i += step) {
      bin += String.fromCharCode.apply(null, u8.subarray(i, i + step));
    }
    const b64 = typeof btoa === 'function'
      ? btoa(bin)
      : Buffer.from(u8).toString('base64');
    return b64.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
  }

  function base64UrlToBytes(str) {
    let s = String(str || '').trim().replace(/-/g, '+').replace(/_/g, '/');
    const pad = s.length % 4;
    if (pad === 2) s += '==';
    else if (pad === 3) s += '=';
    else if (pad === 1) throw new Error('E2EE_INVALID_BASE64');
    if (typeof atob === 'function') {
      const bin = atob(s);
      const out = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
      return out;
    }
    return new Uint8Array(Buffer.from(s, 'base64'));
  }

  function bytesToHex(bytes) {
    let out = '';
    for (let i = 0; i < bytes.length; i++) {
      out += bytes[i].toString(16).padStart(2, '0');
    }
    return out;
  }

  function hexToBytes(hex) {
    const clean = String(hex || '').trim();
    if (clean.length % 2 !== 0) throw new Error('E2EE_INVALID_HEX');
    const out = new Uint8Array(clean.length / 2);
    for (let i = 0; i < out.length; i++) {
      out[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16);
    }
    return out;
  }

  // ================= Pure-JS NIST SP 800-38D AES-256-GCM Fallback =================
  // Guarantees 100% identical ciphertext & auth tags on plain-HTTP intranet/IP servers
  // where browsers hide window.crypto.subtle behind [SecureContext].

  const SBOX = new Uint8Array([
    0x63,0x7c,0x77,0x7b,0xf2,0x6b,0x6f,0xc5,0x30,0x01,0x67,0x2b,0xfe,0xd7,0xab,0x76,
    0xca,0x82,0xc9,0x7d,0xfa,0x59,0x47,0xf0,0xad,0xd4,0xa2,0xaf,0x9c,0xa4,0x72,0xc0,
    0xb7,0xfd,0x93,0x26,0x36,0x3f,0xf7,0xcc,0x34,0xa5,0xe5,0xf1,0x71,0xd8,0x31,0x15,
    0x04,0xc7,0x23,0xc3,0x18,0x96,0x05,0x9a,0x07,0x12,0x80,0xe2,0xeb,0x27,0xb2,0x75,
    0x09,0x83,0x2c,0x1a,0x1b,0x6e,0x5a,0xa0,0x52,0x3b,0xd6,0xb3,0x29,0xe3,0x2f,0x84,
    0x53,0xd1,0x00,0xed,0x20,0xfc,0xb1,0x5b,0x6a,0xcb,0xbe,0x39,0x4a,0x4c,0x58,0xcf,
    0xd0,0xef,0xaa,0xfb,0x43,0x4d,0x33,0x85,0x45,0xf9,0x02,0x7f,0x50,0x3c,0x9f,0xa8,
    0x51,0xa3,0x40,0x8f,0x92,0x9d,0x38,0xf5,0xbc,0xb6,0xda,0x21,0x10,0xff,0xf3,0xd2,
    0xcd,0x0c,0x13,0xec,0x5f,0x97,0x44,0x17,0xc4,0xa7,0x7e,0x3d,0x64,0x5d,0x19,0x73,
    0x60,0x81,0x4f,0xdc,0x22,0x2a,0x90,0x88,0x46,0xee,0xb8,0x14,0xde,0x5e,0x0b,0xdb,
    0xe0,0x32,0x3a,0x0a,0x49,0x06,0x24,0x5c,0xc2,0xd3,0xac,0x62,0x91,0x95,0xe4,0x79,
    0xe7,0xc8,0x37,0x6d,0x8d,0xd5,0x4e,0xa9,0x6c,0x56,0xf4,0xea,0x65,0x7a,0xae,0x08,
    0xba,0x78,0x25,0x2e,0x1c,0xa6,0xb4,0xc6,0xe8,0xdd,0x74,0x1f,0x4b,0xbd,0x8b,0x8a,
    0x70,0x3e,0xb5,0x66,0x48,0x03,0xf6,0x0e,0x61,0x35,0x57,0xb9,0x86,0xc1,0x1d,0x9e,
    0xe1,0xf8,0x98,0x11,0x69,0xd9,0x8e,0x94,0x9b,0x1e,0x87,0xe9,0xce,0x55,0x28,0xdf,
    0x8c,0xa1,0x89,0x0d,0xbf,0xe6,0x42,0x68,0x41,0x99,0x2d,0x0f,0xb0,0x54,0xbb,0x16
  ]);

  const RCON = [0x00, 0x01, 0x02, 0x04, 0x08, 0x10, 0x20, 0x40, 0x80];

  function xtime(a) {
    return ((a << 1) ^ ((a & 0x80) ? 0x1b : 0)) & 0xff;
  }

  function subWord(w) {
    return (
      (SBOX[(w >>> 24) & 0xff] << 24) |
      (SBOX[(w >>> 16) & 0xff] << 16) |
      (SBOX[(w >>> 8) & 0xff] << 8) |
      SBOX[w & 0xff]
    ) >>> 0;
  }

  function rotWord(w) {
    return (((w << 8) | (w >>> 24)) >>> 0);
  }

  function expandKey256(keyBytes) {
    if (keyBytes.length !== 32) throw new Error('E2EE_INVALID_KEY_LEN');
    const w = new Uint32Array(60);
    const dv = new DataView(keyBytes.buffer, keyBytes.byteOffset, 32);
    for (let i = 0; i < 8; i++) {
      w[i] = dv.getUint32(i * 4, false);
    }
    for (let i = 8; i < 60; i++) {
      let t = w[i - 1];
      if (i % 8 === 0) {
        t = (subWord(rotWord(t)) ^ (RCON[i / 8] << 24)) >>> 0;
      } else if (i % 8 === 4) {
        t = subWord(t);
      }
      w[i] = (w[i - 8] ^ t) >>> 0;
    }
    const rk = new Uint8Array(240);
    const rkDv = new DataView(rk.buffer);
    for (let i = 0; i < 60; i++) {
      rkDv.setUint32(i * 4, w[i], false);
    }
    return rk;
  }

  function aes256EncryptBlock(rk, inBlock, outBlock) {
    const s = new Uint8Array(16);
    const t = new Uint8Array(16);
    for (let i = 0; i < 16; i++) s[i] = inBlock[i] ^ rk[i];

    for (let round = 1; round <= 14; round++) {
      const roff = round * 16;
      // SubBytes + ShiftRows
      t[0]  = SBOX[s[0]];  t[1]  = SBOX[s[5]];  t[2]  = SBOX[s[10]]; t[3]  = SBOX[s[15]];
      t[4]  = SBOX[s[4]];  t[5]  = SBOX[s[9]];  t[6]  = SBOX[s[14]]; t[7]  = SBOX[s[3]];
      t[8]  = SBOX[s[8]];  t[9]  = SBOX[s[13]]; t[10] = SBOX[s[2]];  t[11] = SBOX[s[7]];
      t[12] = SBOX[s[12]]; t[13] = SBOX[s[1]];  t[14] = SBOX[s[6]];  t[15] = SBOX[s[11]];

      if (round < 14) {
        // MixColumns + AddRoundKey
        for (let c = 0; c < 16; c += 4) {
          const a0 = t[c], a1 = t[c + 1], a2 = t[c + 2], a3 = t[c + 3];
          const all = a0 ^ a1 ^ a2 ^ a3;
          s[c]     = a0 ^ all ^ xtime(a0 ^ a1) ^ rk[roff + c];
          s[c + 1] = a1 ^ all ^ xtime(a1 ^ a2) ^ rk[roff + c + 1];
          s[c + 2] = a2 ^ all ^ xtime(a2 ^ a3) ^ rk[roff + c + 2];
          s[c + 3] = a3 ^ all ^ xtime(a3 ^ a0) ^ rk[roff + c + 3];
        }
      } else {
        for (let i = 0; i < 16; i++) outBlock[i] = t[i] ^ rk[roff + i];
      }
    }
  }

  function ghashMultiply(xBytes, hWords) {
    let z0 = 0, z1 = 0, z2 = 0, z3 = 0;
    let v0 = hWords[0], v1 = hWords[1], v2 = hWords[2], v3 = hWords[3];

    for (let i = 0; i < 16; i++) {
      const byte = xBytes[i];
      for (let bit = 7; bit >= 0; bit--) {
        if ((byte >>> bit) & 1) {
          z0 = (z0 ^ v0) >>> 0;
          z1 = (z1 ^ v1) >>> 0;
          z2 = (z2 ^ v2) >>> 0;
          z3 = (z3 ^ v3) >>> 0;
        }
        const lsb = v3 & 1;
        v3 = ((v3 >>> 1) | ((v2 & 1) << 31)) >>> 0;
        v2 = ((v2 >>> 1) | ((v1 & 1) << 31)) >>> 0;
        v1 = ((v1 >>> 1) | ((v0 & 1) << 31)) >>> 0;
        v0 = (v0 >>> 1) >>> 0;
        if (lsb) {
          v0 = (v0 ^ 0xe1000000) >>> 0;
        }
      }
    }
    const dv = new DataView(xBytes.buffer, xBytes.byteOffset, 16);
    dv.setUint32(0, z0, false);
    dv.setUint32(4, z1, false);
    dv.setUint32(8, z2, false);
    dv.setUint32(12, z3, false);
  }

  function computeGHash(hBytes, aad, cipher) {
    const hDv = new DataView(hBytes.buffer, hBytes.byteOffset, 16);
    const hWords = new Uint32Array([
      hDv.getUint32(0, false),
      hDv.getUint32(4, false),
      hDv.getUint32(8, false),
      hDv.getUint32(12, false)
    ]);

    const y = new Uint8Array(16);

    const absorb = (data) => {
      if (!data || data.length === 0) return;
      const fullEnd = data.length - (data.length % 16);
      for (let off = 0; off < fullEnd; off += 16) {
        for (let j = 0; j < 16; j++) y[j] ^= data[off + j];
        ghashMultiply(y, hWords);
      }
      if (fullEnd < data.length) {
        for (let j = 0; j < data.length - fullEnd; j++) y[j] ^= data[fullEnd + j];
        ghashMultiply(y, hWords);
      }
    };

    absorb(aad);
    absorb(cipher);

    const lenBlock = new Uint8Array(16);
    const lenDv = new DataView(lenBlock.buffer);
    const aadBits = (aad ? aad.length : 0) * 8;
    const cipBits = cipher.length * 8;
    lenDv.setUint32(0, Math.floor(aadBits / 0x100000000) >>> 0, false);
    lenDv.setUint32(4, aadBits >>> 0, false);
    lenDv.setUint32(8, Math.floor(cipBits / 0x100000000) >>> 0, false);
    lenDv.setUint32(12, cipBits >>> 0, false);

    for (let j = 0; j < 16; j++) y[j] ^= lenBlock[j];
    ghashMultiply(y, hWords);
    return y;
  }

  function gctrCrypt(rk, iv12, input, outBuf, outOffset) {
    const cb = new Uint8Array(16);
    cb.set(iv12, 0);
    const cbDv = new DataView(cb.buffer);
    let counter = 2; // J0 uses counter=1; GCTR payload starts at inc32(J0) = 2
    const ks = new Uint8Array(16);

    for (let off = 0; off < input.length; off += 16) {
      cbDv.setUint32(12, counter >>> 0, false);
      counter = (counter + 1) >>> 0;
      aes256EncryptBlock(rk, cb, ks);
      const chunkLen = Math.min(16, input.length - off);
      for (let j = 0; j < chunkLen; j++) {
        outBuf[outOffset + off + j] = input[off + j] ^ ks[j];
      }
    }
  }

  function fallbackEncryptGCM(keyBytes, iv12, plainBytes, aadBytes) {
    const rk = expandKey256(keyBytes);
    const h = new Uint8Array(16);
    aes256EncryptBlock(rk, new Uint8Array(16), h);

    const out = new Uint8Array(plainBytes.length + GCM_TAG_BYTES);
    gctrCrypt(rk, iv12, plainBytes, out, 0);

    const cipherOnly = out.subarray(0, plainBytes.length);
    const ghash = computeGHash(h, aadBytes, cipherOnly);

    const j0 = new Uint8Array(16);
    j0.set(iv12, 0);
    j0[15] = 1;
    const ej0 = new Uint8Array(16);
    aes256EncryptBlock(rk, j0, ej0);

    for (let i = 0; i < 16; i++) {
      out[plainBytes.length + i] = ghash[i] ^ ej0[i];
    }
    return out;
  }

  function fallbackDecryptGCM(keyBytes, iv12, cipherWithTag, aadBytes) {
    if (cipherWithTag.length < GCM_TAG_BYTES) {
      throw new Error('E2EE_DECRYPT_FAILED');
    }
    const rk = expandKey256(keyBytes);
    const h = new Uint8Array(16);
    aes256EncryptBlock(rk, new Uint8Array(16), h);

    const cipherLen = cipherWithTag.length - GCM_TAG_BYTES;
    const cipherOnly = cipherWithTag.subarray(0, cipherLen);
    const gotTag = cipherWithTag.subarray(cipherLen);

    const ghash = computeGHash(h, aadBytes, cipherOnly);
    const j0 = new Uint8Array(16);
    j0.set(iv12, 0);
    j0[15] = 1;
    const ej0 = new Uint8Array(16);
    aes256EncryptBlock(rk, j0, ej0);

    let diff = 0;
    for (let i = 0; i < 16; i++) {
      diff |= gotTag[i] ^ (ghash[i] ^ ej0[i]);
    }
    if (diff !== 0) {
      throw new Error('E2EE_DECRYPT_FAILED');
    }

    const plain = new Uint8Array(cipherLen);
    gctrCrypt(rk, iv12, cipherOnly, plain, 0);
    return plain;
  }

  // ================= Unified AES-256-GCM Dispatch =================

  let forceFallbackForTest = false;
  const subtleKeyCache = typeof WeakMap === 'function' ? new WeakMap() : null;

  function importSubtleKey(keyBytes, usage) {
    if (subtleKeyCache && keyBytes && typeof keyBytes === 'object') {
      let entry = subtleKeyCache.get(keyBytes);
      if (!entry) {
        entry = {};
        subtleKeyCache.set(keyBytes, entry);
      }
      if (!entry[usage]) {
        entry[usage] = getCryptoObj().subtle.importKey('raw', keyBytes, { name: 'AES-GCM' }, false, [usage]).catch((err) => {
          delete entry[usage];
          throw err;
        });
      }
      return entry[usage];
    }
    return getCryptoObj().subtle.importKey('raw', keyBytes, { name: 'AES-GCM' }, false, [usage]);
  }

  async function encryptGCM(keyBytes, iv12, plainBytes, aadBytes) {
    const plain = plainBytes instanceof Uint8Array ? plainBytes : new Uint8Array(plainBytes);
    const aad = aadBytes instanceof Uint8Array ? aadBytes : new Uint8Array(aadBytes || 0);
    if (!forceFallbackForTest && hasNativeSubtle()) {
      const ck = await importSubtleKey(keyBytes, 'encrypt');
      const params = { name: 'AES-GCM', iv: iv12, tagLength: 128 };
      if (aad.length > 0) params.additionalData = aad;
      const buf = await getCryptoObj().subtle.encrypt(params, ck, plain);
      return new Uint8Array(buf);
    }
    return fallbackEncryptGCM(keyBytes, iv12, plain, aad);
  }

  async function decryptGCM(keyBytes, iv12, cipherWithTag, aadBytes) {
    const cipher = cipherWithTag instanceof Uint8Array ? cipherWithTag : new Uint8Array(cipherWithTag);
    const aad = aadBytes instanceof Uint8Array ? aadBytes : new Uint8Array(aadBytes || 0);
    if (cipher.length < GCM_TAG_BYTES) {
      throw new Error('E2EE_DECRYPT_FAILED');
    }
    if (!forceFallbackForTest && hasNativeSubtle()) {
      try {
        const ck = await importSubtleKey(keyBytes, 'decrypt');
        const params = { name: 'AES-GCM', iv: iv12, tagLength: 128 };
        if (aad.length > 0) params.additionalData = aad;
        const buf = await getCryptoObj().subtle.decrypt(params, ck, cipher);
        return new Uint8Array(buf);
      } catch (_) {
        throw new Error('E2EE_DECRYPT_FAILED');
      }
    }
    return fallbackDecryptGCM(keyBytes, iv12, cipher, aad);
  }

  // ================= Key Generation & URL Fragment Helpers =================

  function generateKey() {
    const raw = randomBytes(32);
    return {
      keyBytes: raw,
      keyString: bytesToBase64Url(raw)
    };
  }

  function extractKeyStringFromHash(hashOrUrl) {
    const raw = String(hashOrUrl || '').trim();
    if (!raw) return '';
    let hashPart = raw;
    const hashIdx = raw.indexOf('#');
    if (hashIdx >= 0) {
      hashPart = raw.slice(hashIdx + 1);
    } else if (raw.includes('://') || raw.startsWith('/')) {
      return '';
    }
    const cleanHash = hashPart.replace(/^[/?#&]+/, '');
    if (cleanHash.includes('=')) {
      try {
        const sp = new URLSearchParams(cleanHash);
        const k = (sp.get('key') || sp.get('k') || '').trim();
        if (k) return k;
      } catch (_) {}
    }
    if (/^[A-Za-z0-9_-]{42,46}$/.test(cleanHash)) {
      return cleanHash;
    }
    return '';
  }

  function parseKey(rawInput) {
    const s = String(rawInput || '').trim();
    if (!s) return null;
    const candidate = extractKeyStringFromHash(s) || s;
    try {
      const bytes = base64UrlToBytes(candidate);
      if (bytes.length !== 32) return null;
      return {
        keyBytes: bytes,
        keyString: bytesToBase64Url(bytes)
      };
    } catch (_) {
      return null;
    }
  }

  // ================= Metadata & Text Note Envelopes =================

  async function encryptMeta(keyBytes, metaObj) {
    const iv = randomBytes(GCM_IV_BYTES);
    const plain = new TextEncoder().encode(JSON.stringify(metaObj));
    const enc = await encryptGCM(keyBytes, iv, plain, AAD_META);
    const combined = new Uint8Array(GCM_IV_BYTES + enc.length);
    combined.set(iv, 0);
    combined.set(enc, GCM_IV_BYTES);
    return 'DRM1.' + bytesToBase64Url(combined);
  }

  async function decryptMeta(keyBytes, metaEnvelope) {
    const s = String(metaEnvelope || '').trim();
    if (!s.startsWith('DRM1.')) throw new Error('E2EE_INVALID_META');
    const combined = base64UrlToBytes(s.slice(5));
    if (combined.length < GCM_IV_BYTES + GCM_TAG_BYTES) throw new Error('E2EE_DECRYPT_FAILED');
    const iv = combined.subarray(0, GCM_IV_BYTES);
    const cipher = combined.subarray(GCM_IV_BYTES);
    const plain = await decryptGCM(keyBytes, iv, cipher, AAD_META);
    return JSON.parse(new TextDecoder().decode(plain));
  }

  async function encryptText(keyBytes, textContent) {
    const iv = randomBytes(GCM_IV_BYTES);
    const plain = new TextEncoder().encode(String(textContent ?? ''));
    const enc = await encryptGCM(keyBytes, iv, plain, AAD_TXT);
    const combined = new Uint8Array(GCM_IV_BYTES + enc.length);
    combined.set(iv, 0);
    combined.set(enc, GCM_IV_BYTES);
    return 'DRT1.' + bytesToBase64Url(combined);
  }

  async function decryptText(keyBytes, cipherEnvelope) {
    const s = String(cipherEnvelope || '').trim();
    if (!s.startsWith('DRT1.')) throw new Error('E2EE_INVALID_TEXT');
    const combined = base64UrlToBytes(s.slice(5));
    if (combined.length < GCM_IV_BYTES + GCM_TAG_BYTES) throw new Error('E2EE_DECRYPT_FAILED');
    const iv = combined.subarray(0, GCM_IV_BYTES);
    const cipher = combined.subarray(GCM_IV_BYTES);
    const plain = await decryptGCM(keyBytes, iv, cipher, AAD_TXT);
    return new TextDecoder().decode(plain);
  }

  // ================= Chunked Streaming File Encryption (DRE2EE01) =================
  // Layout:
  //   Header (32 B): "DRE2EE01" (8 B) | segPlainSize uint32_be (4 B) | baseNonce (12 B) | plainSize uint64_be (8 B)
  //   Segments i = 0..N-1: AES-256-GCM(key, iv = baseNonce ^ uint32_be(i), plainSlice, aad = "DRE2EE01" || uint32_be(i) || isLastByte)

  function deriveSegmentIV(baseNonce12, segIndex) {
    const iv = new Uint8Array(12);
    iv.set(baseNonce12, 0);
    const dv = new DataView(iv.buffer);
    dv.setUint32(8, (dv.getUint32(8, false) ^ (segIndex >>> 0)) >>> 0, false);
    return iv;
  }

  function buildSegmentAAD(segIndex, isLast) {
    const aad = new Uint8Array(13);
    aad.set(FILE_MAGIC, 0);
    const dv = new DataView(aad.buffer);
    dv.setUint32(8, segIndex >>> 0, false);
    aad[12] = isLast ? 1 : 0;
    return aad;
  }

  function buildFileHeader(baseNonce12, plainSize, segPlainSize = PLAIN_SEG_BYTES) {
    const hdr = new Uint8Array(FILE_HEADER_BYTES);
    hdr.set(FILE_MAGIC, 0);
    const dv = new DataView(hdr.buffer);
    dv.setUint32(8, segPlainSize >>> 0, false);
    hdr.set(baseNonce12, 12);
    const hi = Math.floor(plainSize / 0x100000000) >>> 0;
    const lo = plainSize >>> 0;
    dv.setUint32(24, hi, false);
    dv.setUint32(28, lo, false);
    return hdr;
  }

  function parseFileHeader(hdrBytes) {
    if (!hdrBytes || hdrBytes.length < FILE_HEADER_BYTES) {
      throw new Error('E2EE_INVALID_HEADER');
    }
    for (let i = 0; i < 8; i++) {
      if (hdrBytes[i] !== FILE_MAGIC[i]) throw new Error('E2EE_INVALID_HEADER');
    }
    const dv = new DataView(hdrBytes.buffer, hdrBytes.byteOffset, FILE_HEADER_BYTES);
    const segPlainSize = dv.getUint32(8, false);
    if (segPlainSize < 1024 || segPlainSize > 64 * 1024 * 1024) {
      throw new Error('E2EE_INVALID_HEADER');
    }
    const baseNonce = hdrBytes.slice(12, 24);
    const hi = dv.getUint32(24, false);
    const lo = dv.getUint32(28, false);
    const plainSize = hi * 0x100000000 + lo;
    const totalSegments = Math.max(1, Math.ceil(plainSize / segPlainSize));
    const totalEncryptedSize = FILE_HEADER_BYTES + plainSize + totalSegments * GCM_TAG_BYTES;
    return { segPlainSize, baseNonce, plainSize, totalSegments, totalEncryptedSize };
  }

  function encryptedFileSize(plainSize, segPlainSize = PLAIN_SEG_BYTES) {
    const p = Number(plainSize || 0);
    const segs = Math.max(1, Math.ceil(p / segPlainSize));
    return FILE_HEADER_BYTES + p + segs * GCM_TAG_BYTES;
  }

  function generateFileNonceHex() {
    return bytesToHex(randomBytes(GCM_IV_BYTES));
  }

  async function readBlobBytes(blobSlice) {
    if (typeof blobSlice.arrayBuffer === 'function') {
      const ab = await blobSlice.arrayBuffer();
      return new Uint8Array(ab);
    }
    return new Promise((resolve, reject) => {
      const fr = new FileReader();
      fr.onload = () => resolve(new Uint8Array(fr.result));
      fr.onerror = () => reject(fr.error || new Error('FILE_READ_FAILED'));
      fr.readAsArrayBuffer(blobSlice);
    });
  }

  // Produces the exact encrypted byte range [encStart, encEnd) of fileObj on demand without buffering the whole file.
  async function readEncryptedRange(keyBytes, fileObj, baseNonceHex, encStart, encEnd) {
    const plainSize = fileObj.size;
    const totalEnc = encryptedFileSize(plainSize, PLAIN_SEG_BYTES);
    const start = Math.max(0, Math.min(totalEnc, encStart));
    const end = Math.max(start, Math.min(totalEnc, encEnd));
    const out = new Uint8Array(end - start);
    if (out.length === 0) return out;

    const baseNonce = hexToBytes(baseNonceHex);
    const totalSegs = Math.max(1, Math.ceil(plainSize / PLAIN_SEG_BYTES));
    let writePos = 0;
    let cursor = start;

    // 1. Header overlap [0, 32)
    if (cursor < FILE_HEADER_BYTES) {
      const hdr = buildFileHeader(baseNonce, plainSize, PLAIN_SEG_BYTES);
      const takeEnd = Math.min(FILE_HEADER_BYTES, end);
      const slice = hdr.subarray(cursor, takeEnd);
      out.set(slice, writePos);
      writePos += slice.length;
      cursor = takeEnd;
    }

    // 2. Segment overlaps — single combined disk read + parallel multi-segment WebCrypto AES-GCM
    if (cursor < end) {
      const firstBodyOffset = cursor - FILE_HEADER_BYTES;
      const lastBodyOffset = (end - 1) - FILE_HEADER_BYTES;
      const firstSegIdx = Math.min(totalSegs - 1, Math.floor(firstBodyOffset / ENC_SEG_BYTES));
      const lastSegIdx = Math.min(totalSegs - 1, Math.floor(lastBodyOffset / ENC_SEG_BYTES));
      const batchPlainStart = firstSegIdx * PLAIN_SEG_BYTES;
      const batchPlainEnd = Math.min(plainSize, (lastSegIdx + 1) * PLAIN_SEG_BYTES);
      const batchPlain = await readBlobBytes(fileObj.slice(batchPlainStart, batchPlainEnd));

      const segJobs = [];
      for (let segIdx = firstSegIdx; segIdx <= lastSegIdx; segIdx++) {
        const relStart = segIdx * PLAIN_SEG_BYTES - batchPlainStart;
        const relEnd = Math.min(batchPlain.length, relStart + PLAIN_SEG_BYTES);
        const plainBytes = batchPlain.subarray(relStart, relEnd);
        const segIV = deriveSegmentIV(baseNonce, segIdx);
        const segAAD = buildSegmentAAD(segIdx, segIdx === totalSegs - 1);
        segJobs.push(encryptGCM(keyBytes, segIV, plainBytes, segAAD));
      }
      const encryptedSegs = await Promise.all(segJobs);

      for (let i = 0; i < encryptedSegs.length && cursor < end; i++) {
        const segIdx = firstSegIdx + i;
        const segEncStart = FILE_HEADER_BYTES + segIdx * ENC_SEG_BYTES;
        const encSeg = encryptedSegs[i];
        const localStart = Math.max(0, cursor - segEncStart);
        const localEnd = Math.min(encSeg.length, end - segEncStart);
        const slice = encSeg.subarray(localStart, localEnd);
        out.set(slice, writePos);
        writePos += slice.length;
        cursor += slice.length;
      }
    }

    return out;
  }

  // Encrypts an entire small file (< 4 MiB) into a Blob in one pass.
  async function encryptSmallFileToBlob(keyBytes, fileObj, baseNonceHex) {
    const nonceHex = baseNonceHex || generateFileNonceHex();
    const totalEnc = encryptedFileSize(fileObj.size, PLAIN_SEG_BYTES);
    const bytes = await readEncryptedRange(keyBytes, fileObj, nonceHex, 0, totalEnc);
    return new Blob([bytes], { type: 'application/octet-stream' });
  }

  // Decrypts an in-memory encrypted Uint8Array/ArrayBuffer into plaintext segments.
  async function decryptBufferToSegments(keyBytes, encBuffer) {
    const u8 = encBuffer instanceof Uint8Array ? encBuffer : new Uint8Array(encBuffer);
    const hdr = parseFileHeader(u8.subarray(0, FILE_HEADER_BYTES));
    if (u8.length !== hdr.totalEncryptedSize) {
      throw new Error('E2EE_TRUNCATED_STREAM');
    }
    const encSegFull = hdr.segPlainSize + GCM_TAG_BYTES;
    const segments = new Array(hdr.totalSegments);
    let offset = FILE_HEADER_BYTES;
    let totalPlain = 0;
    const PARALLEL_BATCH = 4;

    for (let baseIdx = 0; baseIdx < hdr.totalSegments; baseIdx += PARALLEL_BATCH) {
      const batchEnd = Math.min(hdr.totalSegments, baseIdx + PARALLEL_BATCH);
      const jobs = [];
      for (let segIdx = baseIdx; segIdx < batchEnd; segIdx++) {
        const isLast = segIdx === hdr.totalSegments - 1;
        const segLen = isLast ? (u8.length - offset) : encSegFull;
        if (segLen < GCM_TAG_BYTES) throw new Error('E2EE_TRUNCATED_STREAM');
        const cipherSeg = u8.subarray(offset, offset + segLen);
        offset += segLen;
        const iv = deriveSegmentIV(hdr.baseNonce, segIdx);
        const aad = buildSegmentAAD(segIdx, isLast);
        jobs.push(decryptGCM(keyBytes, iv, cipherSeg, aad));
      }
      const batchPlain = await Promise.all(jobs);
      for (let i = 0; i < batchPlain.length; i++) {
        totalPlain += batchPlain[i].length;
        segments[baseIdx + i] = batchPlain[i];
      }
    }

    if (totalPlain !== hdr.plainSize) {
      throw new Error('E2EE_SIZE_MISMATCH');
    }
    return { segments, plainSize: totalPlain };
  }

  async function decryptBufferToBytes(keyBytes, encBuffer) {
    const { segments, plainSize } = await decryptBufferToSegments(keyBytes, encBuffer);
    if (segments.length === 1) return segments[0];
    const out = new Uint8Array(plainSize);
    let pos = 0;
    for (const seg of segments) {
      out.set(seg, pos);
      pos += seg.length;
    }
    return out;
  }

  async function decryptBufferToBlob(keyBytes, encBuffer, mimeType = 'application/octet-stream') {
    const { segments } = await decryptBufferToSegments(keyBytes, encBuffer);
    return new Blob(segments, { type: mimeType || 'application/octet-stream' });
  }

  // Streams an encrypted HTTP fetch response and decrypts segment-by-segment without buffering 2x ciphertext+plaintext.
  async function fetchAndDecryptToBlob(url, keyBytes, mimeType = 'application/octet-stream', onProgress = null) {
    const res = await fetch(url);
    if (!res.ok) {
      let errData = null;
      try { errData = await res.json(); } catch (_) {}
      const err = new Error(errData?.error || `HTTP ${res.status}`);
      err.apiError = errData;
      throw err;
    }

    if (!res.body || typeof res.body.getReader !== 'function') {
      const ab = await res.arrayBuffer();
      if (onProgress) onProgress(ab.byteLength, ab.byteLength);
      return decryptBufferToBlob(keyBytes, new Uint8Array(ab), mimeType);
    }

    const reader = res.body.getReader();
    const hdrBuf = new Uint8Array(FILE_HEADER_BYTES);
    let hdrFilled = 0;
    let hdr = null;
    let segBuf = null;
    let segFilled = 0;
    let segIdx = 0;
    let encSegFull = 0;
    let receivedTotal = 0;
    let lastProgAt = 0;
    const plainSegments = [];

    const expectedSegLen = (idx) => {
      const isLast = idx === hdr.totalSegments - 1;
      return isLast
        ? (hdr.plainSize - idx * hdr.segPlainSize) + GCM_TAG_BYTES
        : encSegFull;
    };

    while (true) {
      const { done, value } = await reader.read();
      if (value && value.length > 0) {
        receivedTotal += value.length;
        let pos = 0;

        if (!hdr) {
          const takeHdr = Math.min(FILE_HEADER_BYTES - hdrFilled, value.length);
          hdrBuf.set(value.subarray(0, takeHdr), hdrFilled);
          hdrFilled += takeHdr;
          pos += takeHdr;
          if (hdrFilled === FILE_HEADER_BYTES) {
            hdr = parseFileHeader(hdrBuf);
            encSegFull = hdr.segPlainSize + GCM_TAG_BYTES;
            segBuf = new Uint8Array(encSegFull);
          }
        }

        if (hdr && onProgress) {
          const now = typeof performance !== 'undefined' ? performance.now() : Date.now();
          if (receivedTotal >= hdr.totalEncryptedSize || now - lastProgAt >= 60) {
            lastProgAt = now;
            onProgress(receivedTotal, hdr.totalEncryptedSize);
          }
        }

        while (hdr && pos < value.length) {
          if (segIdx >= hdr.totalSegments) {
            throw new Error('E2EE_TRUNCATED_STREAM');
          }
          const wantLen = expectedSegLen(segIdx);
          if (wantLen < GCM_TAG_BYTES || wantLen > segBuf.length) {
            throw new Error('E2EE_TRUNCATED_STREAM');
          }
          const take = Math.min(wantLen - segFilled, value.length - pos);
          segBuf.set(value.subarray(pos, pos + take), segFilled);
          segFilled += take;
          pos += take;

          if (segFilled === wantLen) {
            const isLast = segIdx === hdr.totalSegments - 1;
            const iv = deriveSegmentIV(hdr.baseNonce, segIdx);
            const aad = buildSegmentAAD(segIdx, isLast);
            const plainSeg = await decryptGCM(keyBytes, iv, segBuf.subarray(0, wantLen), aad);
            plainSegments.push(plainSeg);
            segIdx++;
            segFilled = 0;
          }
        }
      }

      if (done) break;
    }

    if (!hdr || segIdx !== hdr.totalSegments || segFilled !== 0) {
      throw new Error('E2EE_TRUNCATED_STREAM');
    }
    return new Blob(plainSegments, { type: mimeType || 'application/octet-stream' });
  }

  // ================= Zero-Dependency Store-ZIP Archive Builder =================
  // Packages locally-decrypted files into a standard UTF-8 ZIP archive in browser memory.

  const CRC32_TABLE = (() => {
    const tbl = new Uint32Array(256);
    for (let i = 0; i < 256; i++) {
      let c = i;
      for (let k = 0; k < 8; k++) {
        c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
      }
      tbl[i] = c >>> 0;
    }
    return tbl;
  })();

  function crc32OfSegments(segments) {
    let crc = 0xffffffff;
    for (const seg of segments) {
      for (let i = 0; i < seg.length; i++) {
        crc = CRC32_TABLE[(crc ^ seg[i]) & 0xff] ^ (crc >>> 8);
      }
    }
    return (crc ^ 0xffffffff) >>> 0;
  }

  function uniqueEntryName(rawName, seen) {
    const clean = String(rawName || 'file').replace(/[\\:*?"<>|]/g, '_').replace(/^\/+/, '') || 'file';
    const key = clean.toLowerCase();
    const count = seen.get(key) || 0;
    seen.set(key, count + 1);
    if (count === 0) return clean;
    const dot = clean.lastIndexOf('.');
    if (dot > 0) {
      return `${clean.slice(0, dot)} (${count + 1})${clean.slice(dot)}`;
    }
    return `${clean} (${count + 1})`;
  }

  async function buildZipBlobFromBlobs(entries) {
    // entries: [{ name: string, blob: Blob }]
    const enc = new TextEncoder();
    const seen = new Map();
    const parts = [];
    const centralParts = [];
    let offset = 0;
    const now = new Date();
    const dosTime = ((now.getHours() << 11) | (now.getMinutes() << 5) | (now.getSeconds() >> 1)) & 0xffff;
    const dosDate = (((Math.max(1980, now.getFullYear()) - 1980) << 9) | ((now.getMonth() + 1) << 5) | now.getDate()) & 0xffff;

    for (const item of entries) {
      const safeName = uniqueEntryName(item.name, seen);
      const nameBytes = enc.encode(safeName);
      const dataBytes = await readBlobBytes(item.blob);
      const size = dataBytes.length >>> 0;
      const crc = crc32OfSegments([dataBytes]);

      const localHdr = new Uint8Array(30 + nameBytes.length);
      const ldv = new DataView(localHdr.buffer);
      ldv.setUint32(0, 0x04034b50, true); // Local file header signature
      ldv.setUint16(4, 20, true);         // Version needed (2.0)
      ldv.setUint16(6, 0x0800, true);     // General purpose bit flag: UTF-8 filename
      ldv.setUint16(8, 0, true);          // Compression method: 0 (Store)
      ldv.setUint16(10, dosTime, true);
      ldv.setUint16(12, dosDate, true);
      ldv.setUint32(14, crc, true);
      ldv.setUint32(18, size, true);
      ldv.setUint32(22, size, true);
      ldv.setUint16(26, nameBytes.length, true);
      ldv.setUint16(28, 0, true);
      localHdr.set(nameBytes, 30);

      const centralHdr = new Uint8Array(46 + nameBytes.length);
      const cdv = new DataView(centralHdr.buffer);
      cdv.setUint32(0, 0x02014b50, true); // Central directory signature
      cdv.setUint16(4, 20, true);         // Version made by
      cdv.setUint16(6, 20, true);         // Version needed
      cdv.setUint16(8, 0x0800, true);     // UTF-8 flag
      cdv.setUint16(10, 0, true);         // Store
      cdv.setUint16(12, dosTime, true);
      cdv.setUint16(14, dosDate, true);
      cdv.setUint32(16, crc, true);
      cdv.setUint32(20, size, true);
      cdv.setUint32(24, size, true);
      cdv.setUint16(28, nameBytes.length, true);
      cdv.setUint16(30, 0, true);
      cdv.setUint16(32, 0, true);
      cdv.setUint16(34, 0, true);
      cdv.setUint16(36, 0, true);
      cdv.setUint32(38, 0, true);
      cdv.setUint32(42, offset >>> 0, true);
      centralHdr.set(nameBytes, 46);

      parts.push(localHdr, item.blob);
      centralParts.push(centralHdr);
      offset += localHdr.length + size;
    }

    const centralSize = centralParts.reduce((s, b) => s + b.length, 0);
    const eocd = new Uint8Array(22);
    const edv = new DataView(eocd.buffer);
    edv.setUint32(0, 0x06054b50, true);
    edv.setUint16(4, 0, true);
    edv.setUint16(6, 0, true);
    edv.setUint16(8, entries.length, true);
    edv.setUint16(10, entries.length, true);
    edv.setUint32(12, centralSize >>> 0, true);
    edv.setUint32(16, offset >>> 0, true);
    edv.setUint16(20, 0, true);

    return new Blob([...parts, ...centralParts, eocd], { type: 'application/zip' });
  }

  const api = {
    PLAIN_SEG_BYTES,
    ENC_SEG_BYTES,
    FILE_HEADER_BYTES,
    hasNativeSubtle,
    generateKey,
    parseKey,
    extractKeyStringFromHash,
    encryptMeta,
    decryptMeta,
    encryptText,
    decryptText,
    encryptedFileSize,
    generateFileNonceHex,
    readEncryptedRange,
    encryptSmallFileToBlob,
    decryptBufferToBytes,
    decryptBufferToBlob,
    fetchAndDecryptToBlob,
    buildZipBlobFromBlobs,
    _setForceFallbackForTest(v) { forceFallbackForTest = Boolean(v); }
  };

  root.ViE2EE = api;
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = api;
  }
})(typeof window !== 'undefined' ? window : globalThis);
