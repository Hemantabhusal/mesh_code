# Theme-Safe Message Bubbles

## Problem

Message bodies become nearly invisible under Fyne's dark theme because the
bubble uses a fixed light rectangle while the label uses the theme foreground
color. Short messages also wrap inside an unnecessarily narrow bubble.

## Design

Use Fyne's native `widget.Card` as the bubble surface so its renderer updates
foreground and background colors for the active light or dark theme. Place the
card in a stack with a transparent 280-pixel minimum-width spacer. Preserve the
current incoming-left/outgoing-right alignment, body wrapping, and state label.

## Verification

Add a GUI regression test requiring a theme-aware card and a useful minimum
width. Run the focused GUI tests repeatedly, then run all Go tests and Go vet.
No message storage, cryptography, packet, API, or firmware behavior changes.
