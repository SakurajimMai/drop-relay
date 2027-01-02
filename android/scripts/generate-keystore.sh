#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_PATH="${ROOT_DIR}/release/drop-relay-release.p12"
KEY_ALIAS="${ANDROID_KEY_ALIAS:-drop-relay-release}"
STORE_PASS="${ANDROID_KEYSTORE_PASSWORD:-}"
KEY_PASS="${ANDROID_KEY_PASSWORD:-}"
DNAME="CN=DropRelay Android, OU=Mobile, O=DropRelay, C=CN"
VALIDITY="10000"
REPO="SakurajimMai/drop-relay"
FORCE="false"
WRITE_LOCAL_PROPS="false"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --out) OUT_PATH="$2"; shift 2 ;;
    --alias) KEY_ALIAS="$2"; shift 2 ;;
    --store-pass) STORE_PASS="$2"; shift 2 ;;
    --key-pass) KEY_PASS="$2"; shift 2 ;;
    --dname) DNAME="$2"; shift 2 ;;
    --validity) VALIDITY="$2"; shift 2 ;;
    --repo) REPO="$2"; shift 2 ;;
    --write-local) WRITE_LOCAL_PROPS="true"; shift ;;
    --force) FORCE="true"; shift ;;
    *)
      echo "Unknown option: $1" >&2
      exit 1
      ;;
  esac
done

if [[ -f "${OUT_PATH}" && "${FORCE}" != "true" ]]; then
  echo "Error: Keystore already exists at ${OUT_PATH} (pass --force to overwrite)." >&2
  exit 1
fi

if [[ -z "${STORE_PASS}" ]]; then
  STORE_PASS="$(head -c 64 /dev/urandom | tr -dc 'A-Za-z0-9' | head -c 32)"
fi
if [[ -z "${KEY_PASS}" ]]; then
  KEY_PASS="${STORE_PASS}"
fi

KEYTOOL_BIN="keytool"
if [[ -n "${JAVA_HOME:-}" && -x "${JAVA_HOME}/bin/keytool" ]]; then
  KEYTOOL_BIN="${JAVA_HOME}/bin/keytool"
fi

mkdir -p "$(dirname "${OUT_PATH}")"
rm -f "${OUT_PATH}"

"${KEYTOOL_BIN}" -genkeypair \
  -noprompt \
  -storetype PKCS12 \
  -keystore "${OUT_PATH}" \
  -alias "${KEY_ALIAS}" \
  -keyalg RSA \
  -keysize 4096 \
  -validity "${VALIDITY}" \
  -storepass "${STORE_PASS}" \
  -keypass "${KEY_PASS}" \
  -dname "${DNAME}"

chmod 600 "${OUT_PATH}"

if [[ "${WRITE_LOCAL_PROPS}" == "true" ]]; then
  PROPS_FILE="${ROOT_DIR}/keystore.properties"
  cat > "${PROPS_FILE}" <<EOF
storeFile=${OUT_PATH}
storePassword=${STORE_PASS}
keyAlias=${KEY_ALIAS}
keyPassword=${KEY_PASS}
EOF
  chmod 600 "${PROPS_FILE}"
fi

echo "Generated Android Release Keystore at ${OUT_PATH} (alias=${KEY_ALIAS})"
