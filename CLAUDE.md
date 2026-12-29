# Matrix

## Rendering modes

Matrix has two rendering modes. Use these names in code comments, docs, commit messages and conversation:

- **Text Mode**: the UI is drawn with terminal cells (block elements, box drawing, braille and other glyphs).
- **Pixel Mode**: surfaces and controls are drawn as images.

Terminal graphics protocols and glyph techniques are implementation details behind these two modes. Do not
name them when discussing the UI. Name them only when working on the code that implements them.

## Text Mode comes first

Text Mode is about 95% of real use. It is the product, not a fallback, so do not call it one.

- Design, build and review every component in Text Mode first. Pixel Mode is an enhancement added afterwards.
- A component is not done until it looks right in Text Mode.
- Do not carry a Pixel Mode effect (soft shadows, bevels, sub-cell rims, corner radii) into Text Mode as an
  approximation. Use what cells draw cleanly, or leave the effect out.
- Judge visual changes by Text Mode output, and show Text Mode in mockups and screenshots.

## Text Mode is a web UI

A Text Mode screen is a web UI. It must not look as if it came out of a terminal.

- Design a component as for a page on the web. Do not start from what terminal programs do. How it is drawn is a
  detail of the implementation: do not describe a design, explain it or excuse it by the grid of the terminal.
- Text has one size in Text Mode. Say so plainly where it matters, and get hierarchy from weight, color and space. Do
  not make a box larger in place of what is in it.
- A page has one fill. Its regions are set apart by space and by thin, quiet lines: a line between the sidebar and the
  page, a line below the tabs, and a card, which is a region with a thin rounded line around it and room inside. A
  screen is not a set of slabs in different greys. No title set into a frame, no bars or brackets as marks, no drawn
  drop shadow.
- Only what is used or filled in has a fill of its own: a control, a well such as a text field or a block of code, a
  row that is selected, and what lies above the page, such as a menu or a dialog. Such a box has half a row of its fill
  above and below (`style.FramePad`), so it has the proportions of a control on a page. Tabs are labels on a line, with
  the accent below the one that shows.
- Things have room. A row of a list, a tree or a menu has half a row of space above and below its text, options and
  checkboxes below each other have a row between them, and a button is three rows high unless it is in a line of text.
  Do not make things small to save rows: a page scrolls.
- A page is laid out as a page: the navigation at its edge, what there is to read in one column that scrolls as a
  whole, and cards beside or below it. Not as panes that tile the screen, each with a scrollbar of its own.
- An icon button has an icon and a tooltip, not a word, and is as large as any button. The tooltip names what it does
  and shows its key on a keycap (`Shortcut`). A tree opens with chevrons.
- A scrollbar shows while the reader is at what it scrolls. It is not a line or a bar that is there all the time.
- Fix a fault where it is. Do not move it: a hint glued into a string, a box made larger around something small, or a
  mark swapped for another mark is the same fault in another place.
- There is one accent. It is for what is current, and for what has the focus. All else is neutral.
- The focus shows on the control that has it, as a change of its fill. Not as a bar beside it, an underlined label, or
  a heading that changes color.
- Keys are not listed on the screen all the time. A key is written on the control that it is for, such as a search
  button, shown in a tooltip, and listed in a dialog that `?` opens. A screen has no help bar at its foot, no counter
  of pages, no word that is a button without looking like one, and no `..` row to go up a folder.
- Before adding anything to a screen, ask whether a page on the web would have it. If not, leave it out.
- Judge a visual change by screenshots of the running app in a real terminal emulator, next to the reference UI. Never
  judge it by a dump of the screen as text. The harness for that is `examples/.scratch/shots` (`real.py`, `snap.py`),
  which is working material outside of the repository.
