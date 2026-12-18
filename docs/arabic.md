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
5. **Letters are shaped by Couik.** Each Arabic letter is replaced by its
   joined form (Unicode Arabic Presentation Forms): initial, medial, final or
   isolated, picked from its neighbours in reading order. Lam followed by alef
   becomes one lam-alef ligature cell.
6. **Right-aligned.** Lines of Arabic are anchored to the right margin.

The text you type is never reordered or reshaped. Only the painted cells are
changed, and every painted cell remembers its logical position, so the cursor,
the correct/wrong results and the WPM/accuracy stats work exactly as they do in
English.

### Why Couik shapes the letters

Terminals that join Arabic letters themselves do it on the cells in the order
they are painted. After reordering, that order is reversed, so the terminal
joins letters on the wrong side, and a reversed "ال" turns into a lam-alef
ligature that leaves an empty cell in the middle of a word. Terminals also
split a word into separate pieces whenever the colour changes, so colouring one
wrong letter red broke the word apart.

Presentation forms are already joined glyphs. Terminals do not join them again,
so:

- letters connect correctly in every terminal and with any colours;
- every letter is coloured on its own, the same as English: green when right,
  red when wrong, yellow and underlined under the cursor;
- there are no empty cells inside words, and spaces between words are plain
  single cells.

A lam-alef ligature is one cell for two letters. It shows the more important
of the two states, so the cursor or a mistake on either letter stays visible,
and the line width never changes while you type.

## Terminal setup

Nothing to set up in most terminals.

Some terminals reorder right-to-left text themselves. With Couik's layout on
top, the text would be reordered twice and read backwards. At start Couik sends
the escape sequences that switch this off (ECMA-48 BDSM explicit mode, used by
VTE, and mintty's bidi switch) and restores them on exit. Terminals that do not
support them ignore them.

| Terminal | Behaviour | Action |
| :-- | :-- | :-- |
| Ghostty, kitty, Alacritty, WezTerm, iTerm2, Windows Terminal | No RTL reordering | None |
| GNOME Terminal, Tilix, XFCE4 Terminal, other VTE-based terminals | Reordering switched off by Couik | None |
| mintty (Git Bash, Cygwin, WSLtty) | Reordering switched off by Couik | None |
| Konsole | Cannot be switched off with an escape sequence | Couik detects Konsole and leaves the layout to it |

`COUIK_RTL` overrides the detection:

```bash
COUIK_RTL=off couik -l arabic   # let the terminal do the layout
COUIK_RTL=on couik -l arabic    # force Couik's layout, e.g. in Konsole with bidi off
```

How to tell if something is wrong: the first word of a line should be on the
right. If it is on the left and the letters read backwards, the text is being
reordered twice; try the other `COUIK_RTL` setting.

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

- **kitty / Alacritty**: install the font and it is picked up as a fallback.

Good choices are monospaced Arabic fonts such as
[Kawkab Mono](https://github.com/aliftype/kawkab-mono), or fonts that already
cover Arabic such as DejaVu Sans Mono. Proportional Arabic fonts (Noto Naskh
Arabic, Noto Sans Arabic) also work, but their spacing inside a fixed grid
looks uneven.

### Windows

Windows Terminal paints left to right and needs no setup. Arabic falls back to a
system font automatically. In Git Bash (mintty) Couik switches off mintty's own
reordering.

## Troubleshooting

| Symptom | Cause | Fix |
| :-- | :-- | :-- |
| Line starts on the left and letters read backwards | Terminal reorders RTL text, so it is flipped twice | Try `COUIK_RTL=off` (or `on` if you set it) |
| Line starts on the right but words look stretched or cramped | Font substitution, letters wider or narrower than the cell | Install a monospaced Arabic font |
| Boxes instead of letters | The font has no Arabic Presentation Forms | Use a font that has them, such as DejaVu Sans Mono or Kawkab Mono |
| Numbers appear in the wrong place | Report it with the exact text; numbers should stay left to right inside an Arabic line | — |
| Cursor or results point at the wrong letter | Report it; painted cells must map back to logical positions | — |

## Limitations

- **Cell grid.** Every letter occupies one fixed-width cell, so Arabic words
  look wider than in a text editor. No terminal app can avoid this.
- **Only the lam-alef ligature.** Presentation forms cover the standard
  joined forms and the lam-alef ligature. Fonts with extra calligraphic
  ligatures do not use them in a terminal grid.
- **Terminal-side layout.** With `COUIK_RTL=off` (and in Konsole by default)
  the terminal does the reordering and shaping, and Couik paints plain logical
  text. How words join while colours change then depends on the terminal.

## Development notes

Files:

- `pkg/ui/bidi.go` — reordering (`visualCells`), shaping and reordering for
  paint (`paintCells`), RTL detection (`hasRTL`), the `COUIK_RTL` switch and
  terminal bidi escape sequences, `renderRuns` (batches cells that share a
  style), and `visualString` for one-line text such as the quote source on the
  results screen.
- `pkg/ui/shape.go` — Arabic joining and presentation forms (`shape`).
- `pkg/ui/view.go` — builds the lines and styles each cell.
- `pkg/ui/bidi_test.go` — reordering, shaping, styling and view tests.

Run the tests with:

```bash
go test ./pkg/ui/
```

When changing the renderer, keep these invariants:

- The target (`m.Session.Target`) stays in logical order. Only painted cells
  are reordered and shaped, and each cell keeps the logical index it came from.
- Reordering and shaping happen per line, using the same line boundaries as
  the cursor and windowing logic.
- Shaping uses logical order; joining must not depend on paint order.
- Arabic uses the same per-letter styles as English.
- Text without right-to-left characters must keep taking the plain
  left-to-right path.
