#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 ]]; then
    echo "Usage: $0 <path-to-Info.plist>" >&2
    exit 1
fi

PLIST="$1"
if [[ ! -f "$PLIST" ]]; then
    echo "Info.plist not found: $PLIST" >&2
    exit 1
fi

PLISTBUDDY="/usr/libexec/PlistBuddy"
if [[ ! -x "$PLISTBUDDY" ]]; then
    echo "PlistBuddy not found (required on macOS to patch iOS Info.plist)" >&2
    exit 1
fi

set_or_add() {
    local key="$1"
    local type="$2"
    local value="$3"
    if "$PLISTBUDDY" -c "Print :$key" "$PLIST" >/dev/null 2>&1; then
        "$PLISTBUDDY" -c "Set :$key $value" "$PLIST"
    else
        "$PLISTBUDDY" -c "Add :$key $type $value" "$PLIST"
    fi
}

if ! "$PLISTBUDDY" -c "Print :NSAppTransportSecurity" "$PLIST" >/dev/null 2>&1; then
    "$PLISTBUDDY" -c "Add :NSAppTransportSecurity dict" "$PLIST"
fi
set_or_add "NSAppTransportSecurity:NSAllowsLocalNetworking" bool true
set_or_add "NSLocalNetworkUsageDescription" string "Mesh Chat connects to your local Heltec LoRa node over Wi-Fi (192.168.4.1) to exchange encrypted messages."

echo "Patched iOS local-network permissions in $PLIST"
