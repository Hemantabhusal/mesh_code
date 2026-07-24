# Mobile Android Build

## Prerequisites

- Go 1.26+
- Android SDK and NDK 27.0.12077973 installed at `~/Android/Sdk`
- `gomobile` installed: `go install golang.org/x/mobile/cmd/gomobile@latest && gomobile init`

## Build

```bash
# Build the Go AAR
make mobile-aar

# Build the Android APK (requires Gradle)
make mobile-apk

# Install on a connected device
make mobile-install
```

## Architecture

```
client/mobile/mesh.go    — Go gomobile bindings (same backend, JSON bridge)
android/                 — Android Kotlin project
  app/libs/mesh.aar      — Generated Go library (built by make mobile-aar)
  app/src/main/kotlin/   — Kotlin UI (Material Design)
    np/edu/ioe/mesh/ui/
      MainActivity.kt           — Entry point, fragment navigation
      SetupFragment.kt          — Node URL + peer node configuration
      ConversationListFragment.kt — Contact list + connect/check messages
      ConversationFragment.kt   — Message composer + send/receive display
```

The mobile app reuses the same Go backend (`security`, `protocol`, `message`,
`nodeapi`, `history`, `chat`, `contact`, `profile`) compiled into a native
Android library via gomobile. The Heleec firmware requires no changes — the
same Wi-Fi AP and HTTP API serve both desktop and mobile clients.

Complex Go return types (contact lists, messages, sync results) are passed
through JSON strings to match gomobile's type constraints. The Kotlin UI
parses these with `org.json.JSONArray`/`JSONObject`.
