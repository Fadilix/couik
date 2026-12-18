# Arabic (right-to-left) support

Couik types Arabic in quote, words and time mode. This page covers how the
rendering works, how to set up your terminal, and what to do when something
looks wrong.

```bash
couik -l arabic                        # one-off flag
couik config set language arabic       # persist as default
```

`Ctrl+N` cycles the language while typing: English → French → Arabic.

## How it works

Terminals draw one character per grid cell, left to right. They do not reorder
Arabic, so a line stored in reading order (`القلب في مسيره`) is painted
backwards. Couik does the reordering itself, at paint time:

1. **Line breaks are unchanged.** Text is still wrapped into lines by the same
   width logic as English, so the cursor math and windowing stay valid.
2. **Each line is put in visual order** with the Unicode Bidirectional
   Algorithm (UAX #9), using `golang.org/x/text/unicode/bidi`. The first word of
   a line ends up on the right.
3. **Numbers and Latin words keep their own order.** `كتب 42 العلم` is painted
   as `ملعلا 42 بتك`, not with `42` reversed.
4. **Brackets are mirrored** inside right-to-left runs (`(نص)` becomes `(صن)`),
   and vowel marks stay attached to the letter they belong to.
5. **Right-aligned.** Lines of Arabic are anchored to the right margin.

The text you type is never reordered or reshaped. Only the painted cells are
reordered, and every painted cell remembers its logical position, so the
cursor, the correct/wrong results and the WPM/accuracy stats work exactly as
they do in English.

### Why colours are per word

Terminal renderers join Arabic letters inside a *shaping run*. Ghostty, for
example, starts a new run whenever the foreground colour, bold or underline
changes between cells (background colour is allowed to change). A colour change
in the middle of a word therefore splits the word and the letters stop
connecting, which is why Couik colours Arabic differently from English:

| Element | English/French | Arabic |
| :-- | :-- | :-- |
| Finished word | green letters, red letters for mistakes | green word, red word if it contains a mistake |
| Word being typed | — | bright text |
| Upcoming words | grey letters | grey words |
| Cursor | yellow, underlined | grey background behind the letter |
| Wrong letter | red letter | red background behind the letter |
| Ghost | purple, faint, underlined | purple background behind the letter |

Only background colours change inside a word, so the letters stay joined.

## Terminal setup

Couik expects the terminal to paint text left to right and nothing else. That
is the default in Ghostty, kitty and Alacritty.

Some terminals reorder right-to-left text themselves. With Couik's layout on
top, the text gets reordered twice and reads backwards. For those terminals
start Couik with `COUIK_RTL=off`, which turns off Couik's layout and leaves the
ordering to the terminal.

| Terminal | Behaviour | Action |
| :-- | :-- | :-- |
| Ghostty | No RTL reordering (it forces left-to-right shaping) | None |
| kitty, Alacritty | No RTL reordering | None |
| GNOME Terminal, Tilix, XFCE4 Terminal, and other VTE-based terminals | Reorder RTL text by default (VTE `enable-bidi` defaults to on) | `COUIK_RTL=off` |
| Windows Terminal (recent versions) | Includes bidi rendering | `COUIK_RTL=off` if lines read backwards |
| Konsole | Bidi rendering can be enabled in the profile | `COUIK_RTL=off` if lines read backwards |

How to tell which case you are in: look at the first word of a line. It should
be on the right. If it is on the left and the letters read backwards, the
terminal is doing its own ordering; retry with `COUIK_RTL=off` (or without it,
if you had it set).

### Fonts

Arabic needs a font with Arabic glyphs. When the main font has none, the
terminal substitutes another font, and the substituted glyphs are often
narrower or wider than the grid cell, which makes words look stretched or
cramped.

- **Ghostty**: fonts are tried in order, so list a monospaced Arabic font after
  your main one:

  ```
  font-family = JetBrains Mono
  font-family = Kawkab Mono
  ```

  Ghostty also splits shaping runs around its own cursor position, even when
  the cursor is hidden (Bubble Tea, the UI toolkit Couik uses, hides it). To
  rule that out completely:

  ```
  font-shaping-break = no-cursor
  ```

- **kitty / Alacritty**: install the font and it is picked up as a fallback.

Good choices are monospaced Arabic fonts such as
[Kawkab Mono](https://github.com/aliftype/kawkab-mono), or fonts that already
cover Arabic such as DejaVu Sans Mono. Proportional Arabic fonts (Noto Naskh
Arabic, Noto Sans Arabic) also work, but their spacing inside a fixed grid
looks uneven.

### Windows

Use the same rules. In Windows Terminal, Arabic falls back to a system font
automatically; if lines read backwards, set the environment variable before
starting:

```
set COUIK_RTL=off
couik -l arabic
```

## Troubleshooting

| Symptom | Cause | Fix |
| :-- | :-- | :-- |
| Line starts on the left and letters read backwards | Terminal reorders RTL text, so it is flipped twice | `COUIK_RTL=off` |
| Line starts on the right but words look stretched or cramped | Font substitution, letters wider or narrower than the cell | Install a monospaced Arabic font |
| Letters inside a word look disconnected | Something splits the shaping run: a foreground colour, bold or underline change, or the terminal cursor | Upgrade to a build with per-word colours; in Ghostty add `font-shaping-break = no-cursor` |
| Numbers appear in the wrong place | Report it with the exact text; numbers should stay left to right inside an Arabic line | — |
| Cursor or results point at the wrong letter | Report it; painted cells must map back to logical positions | — |

## Limitations

- **Cell grid.** Every letter occupies one fixed-width cell, so Arabic words
  look wider than in a text editor. No terminal app can avoid this.
- **Ligatures.** Terminals that force left-to-right shaping do not produce
  right-to-left ligatures such as the lam-alef ligature; the two letters are
  drawn separately.
- **Bidi-capable terminals.** With `COUIK_RTL=off` the terminal does the
  reordering. Couik then paints plain logical text, so per-word colours and
  mirrored brackets are not applied.

## Development notes

Files:

- `pkg/ui/bidi.go` — reordering (`visualCells`), RTL detection (`hasRTL`), the
  `COUIK_RTL` switch, and `visualString` for one-line text such as the quote
  source on the results screen.
- `pkg/ui/rtl_style.go` — per-word foreground and background-only per-letter
  marks, plus `renderRuns`, which batches cells that share a style.
- `pkg/ui/view.go` — builds the lines and calls the two above.
- `pkg/ui/bidi_test.go` — reordering, styling and view tests.

Run the tests with:

```bash
go test ./pkg/ui/
```

When changing the renderer, keep these invariants:

- The target (`m.Session.Target`) stays in logical order. Only painted cells
  are reordered, and each cell keeps the logical index it came from.
- Reordering happens per line, using the same line boundaries as the cursor
  and windowing logic.
- Within an Arabic word, only the background colour may change between
  letters; the foreground, bold and underline must stay the same for the
  letters to join.
- Text without right-to-left characters must keep taking the plain
  left-to-right path.
