# Matrix Demo Tape — 174 BPM Drum & Bass Showcase
# Run from repo root: vhs demo.tape

Output docs/demo.gif

Require go

Set Shell "bash"
Set FontFamily "JetBrainsMono Nerd Font"
Set FontSize 14
Set Width 1220
Set Height 740
Set Padding 12
Set Margin 14
Set MarginFill "#0D1016"
Set BorderRadius 10
Set Framerate 30
Set TypingSpeed 32ms
Set CursorBlink false
Set LoopOffset 0

Set Theme { "name": "Matrix Dark", "black": "#11141B", "red": "#FF5C77", "green": "#00E676", "yellow": "#FFD166", "blue": "#4CC9F0", "magenta": "#B388FF", "cyan": "#2EE6C5", "white": "#E6E7EE", "brightBlack": "#4A5263", "brightRed": "#FF7A90", "brightGreen": "#4FFFA1", "brightYellow": "#FFE08A", "brightBlue": "#7AD9F7", "brightMagenta": "#CFB5FF", "brightCyan": "#6AF2DA", "brightWhite": "#F5F7FA", "background": "#181C24", "foreground": "#E6E7EE", "selectionBackground": "#1D382B", "cursor": "#00E676" }

# Pre-build all example binaries off-screen so cuts hit on the beat with zero compile stall.
# Pin MATRIX_GRAPHICS=off so VHS (xterm.js) uses Matrix's full-screen TrueColor Unicode pixel blitters cleanly.
Hide
Type "export TERM=xterm-256color COLORTERM=truecolor MATRIX_GRAPHICS=off"
Enter
Type "mkdir -p docs /tmp/matrix-demo && (cd examples && go build -o /tmp/matrix-demo/neo-studio ./neo-studio && go build -o /tmp/matrix-demo/inline-agent ./inline-agent && go build -o /tmp/matrix-demo/counter ./counter) && echo __MATRIX_DEMO_READY__"
Enter
Wait+Screen@60s /__MATRIX_DEMO_READY__/
Type "clear && /tmp/matrix-demo/neo-studio"
Enter
Sleep 600ms
# Jump straight into Gallery -> Matrix Rain so Frame 1 opens on live phosphor digital rain.
Type "4"
Sleep 150ms
Type "["
Sleep 250ms
Show

# ============================================================================
# BARS 1-4 (174 BPM) — INTRO: MATRIX RAIN -> 3D / SHADER GALLERY & BLITTER BREAK
# ============================================================================

# Live 3-layer parallax Matrix digital rain
Sleep 1.4s

# Cut to 3D Phong Torus + bouncy spring zoom punch
Type "]"
Sleep 600ms
Type "+"
Sleep 180ms
Type "+"
Sleep 550ms

# Cut to Crystal & Orbits + rapid blitter breakbeat (Auto -> Sextant -> Quadrant -> Half-Block -> Braille -> ASCII -> Auto)
Type "]"
Sleep 950ms
Type "b"
Sleep 300ms
Type "b"
Sleep 300ms
Type "b"
Sleep 300ms
Type "b"
Sleep 400ms
Type "b"
Sleep 300ms
Type "b"
Sleep 300ms

# Cut to OKLCH Plasma -> pop bottom-right Settings tab -> Julia Fractal -> close tab
Type "]"
Sleep 950ms
Type "h"
Sleep 700ms
Type "]"
Sleep 1.1s
Type "h"
Sleep 250ms

# ============================================================================
# BARS 5-10 — MAIN DROP: DARK OBSIDIAN + GREEN ACCENT NEO STUDIO UI
# ============================================================================

# Slam into Controls tab (Obsidian Slate + Matrix green accent)
Type "1"
Sleep 900ms

# FLIP spring elevation deck reorder
Type "o"
Sleep 500ms

# Glass mode ON + 4-corner directional light sweep on the beat
Type "g"
Sleep 500ms
Type "l"
Sleep 340ms
Type "l"
Sleep 340ms
Type "l"
Sleep 340ms

# 6-seed OKLCH palette strobe snapping back to Matrix Green
Type "c"
Sleep 340ms
Type "c"
Sleep 340ms
Type "c"
Sleep 340ms
Type "c"
Sleep 340ms
Type "c"
Sleep 340ms
Type "c"
Sleep 550ms

# Second FLIP spring reorder + solid convex bevel
Type "o"
Sleep 450ms
Type "g"
Sleep 250ms
Type "v"
Sleep 450ms

# Tab 2: Derived OKLCH Palette + inverted Light Island -> live polarity flip!
Type "2"
Sleep 950ms
Type "m"
Sleep 850ms
Type "m"
Sleep 450ms

# Tab 3: Forms — code editor, LoadingMatrix, semantic Accordion
Type "3"
Sleep 850ms

# Blur TextArea before opening Command Palette, flash palette, then clean exit
Tab
Sleep 120ms
Ctrl+K
Sleep 750ms
Escape
Sleep 200ms
Ctrl+C
Sleep 250ms

# ============================================================================
# BARS 11-14 — BREAKDOWN: SCROLLBACK-PRESERVING INLINE CODING AGENT
# ============================================================================

Hide
Type "clear && /tmp/matrix-demo/inline-agent"
Enter
Sleep 450ms
Show

Sleep 350ms
Type@35ms "/fix"
Sleep 550ms
Enter
# Watch planning steps stream into scrollback -> Proposed Patch diff card appears
Sleep 1.75s
# Hold on syntax-highlighted unified diff + Approve/Reject confirm bar
Sleep 1.15s
Enter
# Watch verification tests stream green to completion
Sleep 1.85s
Ctrl+C
Sleep 250ms

# ============================================================================
# BAR 15 — OUTRO RISER: COUNTER SPRING SURGE -> LOOP BACK TO MATRIX RAIN
# ============================================================================

Hide
Type "clear && /tmp/matrix-demo/counter"
Enter
Sleep 450ms
Show

Sleep 350ms
# Rapid spring surge from 50% -> 82% (crosses 80% threshold into green)
Type@22ms "++++++++++++++++++++++++++++++++"
Sleep 550ms
# Quick light/dark polarity flash
Type "m"
Sleep 400ms
Type "m"
Sleep 400ms
Ctrl+C

Hide
Sleep 200ms
Type "rm -rf /tmp/matrix-demo"
Enter
Sleep 100ms
