# Themes overview

Compare the built-in themes by the site you run and the layout you prefer.
All three ship with Cress, work without JavaScript or external resources,
support every page type, and include English and German labels. Select one
with `cress site init --theme <name>`, or change `[theme] name` in
`cress.toml` at any time.

## Before you choose

You need a site created with `cress site init`, as described in the
[user guide](USER.md). To compare themes on your own content, create a
separate test site for each theme and preview them side by side.

## Choose a theme

| Theme | Choose it for | Main distinction |
|-------|---------------|------------------|
| [Poppy](#poppy) | Freelancers and personal sites | Calm single reading column on off-white with dark green accents. |
| [Clover](#clover) | Established small businesses | Header bar and a solid dark blue title block on white. |
| [Anemone](#anemone) | Makers, shops, and cafés | Paper tones, serif headings, and side navigation on wide screens. |

Every screenshot uses the same default Cress scaffold and a 1440 by 900
viewport in light mode. Only the selected theme changes. The
[developer guide](DEVELOPER.md#comparable-screenshots) describes the capture
settings.

## Poppy

![Poppy scaffold landing page: a large dark green headline, a short introduction, an outlined button, and a placeholder image in one centered column.](assets/poppy.webp)

Poppy is the default theme. Header, headline, and content share one centered
column on an off-white background, with dark green links and an outlined
button. Headings use the system sans-serif font.

It suits freelancers and personal sites with a few pages and an occasional
journal entry. List pages stack entries in the same column. Title images are
cropped to a wide frame, so choose photos with the subject near the center.

## Clover

![Clover scaffold landing page: a light header bar, white headline text on a dark blue block, a filled button, and a placeholder image.](assets/clover.webp)

Clover places the logo and navigation in a light header bar. Page titles sit
on a solid dark blue block, and buttons are filled. The layout is wider than
Poppy's and reads more formal.

It suits established small businesses that publish offers and updates. On
wider screens, list entries with an image show a small cropped picture beside
the text. Title images are cropped to fit their frame.

## Anemone

![Anemone scaffold landing page: navigation in a left column, a large serif headline, and a framed placeholder image on a warm paper background.](assets/anemone.webp)

Anemone uses warm paper tones and large serif headings. On wide screens, the
logo and navigation move into a left column. Framed photos inside the text
tilt slightly; the tilt is off on small screens and when visitors prefer
reduced motion.

It suits makers, shops, and cafés with photos of their work. List entries
with an image show it beside the text on wide screens, cropped to a 4:3 frame.
Page title images keep their proportions instead of using that crop. Only
the image tilts in a framed content photo; its caption stays straight.

## Next steps

- [Customization guide](CUSTOMIZE.md): adjust colors, fonts, and styles of
  the theme you chose.
- [cress-themes overview](https://github.com/cozybadgerde/cress-themes/blob/trunk/docs/THEMES.md):
  compare more themes maintained by Cozy Badger, and
  [install one](USER.md#installing-a-theme).
- [Theme developer guide](THEME-DEVELOPMENT.md): build your own theme.
