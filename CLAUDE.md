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
