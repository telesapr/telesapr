# The themes

Written 2026-12-28.

The window has a dark look and a light one, and takes either from the desktop on request
(`Application.SetTheme`, `pkg/ui/theme.go`). What the user sees of it is in
`doc/guide/interface.md`, "Dark and light".

- **One palette, held by the application.** `Application.palette` is a pointer to `darkPalette` or
  `lightPalette`, which nothing writes to. The dark one is what the window has always looked like,
  to the pixel: the drawing goldens hold it.
- **A colour of the property browser is a letter.** `%Fx` and `%Bx` name `text` and `field` colours
  of the palette. A new letter is a line in each palette; `TestPaletteContrast` then checks that
  the text is read on every ground, and that no letter is in one theme only. Any other colour of
  the toolbar or a button is a field of `palette`.
- **The model is recoloured only as it is drawn on the screen** (`pkg/ui/theme_canvas.go`).
  Styles are kept in drawings and settings, so a theme must not write to them. `styleStroke` and
  `styleColor`, which everything on the canvas takes its colours from, show a style that still has
  the colour it was made with in the light palette's colour for it. A colour the user set is
  shown as it is. The same goes for the background, and for solids (`solidShown`, on a copy of
  the mesh). Black is the default background, so a black one the user means can't be told from it:
  in the light theme it is light.
- **On a dark background of the user's own, the light theme draws the model as the dark one does**,
  since its dark lines would not be seen there.
- **Pictures and exports have the drawing's colours in every theme.** Vector and mesh exports read
  the styles themselves (`Sketch.StyleColor`, with its own rule for white lines). A picture is
  drawn with `graphicsWindow.plain` set. File > Export > Image draws one more frame for it, which
  is not shown. `TestThemeKeepsWhatIsWritten` compares the bytes.
- **Light solids need more ambient light.** A face that looks at the user gets only the ambient
  light, 0.3 of its colour by default, which is nearly black. `canvasColors.lit` moves a share of
  the lights into it, so solids of any colour are paler on the light canvas.
- **Hovered is violet on light, not yellow**, and lit lines are two pixels wider. No shade of yellow
  has both contrast on white and distance from the orange of a free line.
- **Icons are drawn once, for black.** `iconForLight` (`pkg/ui/theme_icons.go`) turns black into
  transparency, white into ink and a colour into a darker one of its hue. `TestLightIcons` counts
  the pixels seen on the light toolbar.
- **The platform's own parts** follow through `platform.ThemeHost`. On the desktop, takigo's widgets
  take their colours when they are made, so `SetDark` (`pkg/platform/tkgui/theme.go`) gives new ones
  to those that stay: the menus, the scrollbars, the console and the guide. The console's box is
  made again, since a text's cursor keeps its colour. In the browser it is one class on the page's
  root, and `web.css` does the rest.
- **The desktop's look** is read at the start and when the theme is chosen, since takigo is not told
  of a change. The browser says when it changes (`matchMedia`), and the window follows at once.
