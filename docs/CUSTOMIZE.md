# Customization guide

Give your site its own colors, logo, fonts, and styles, and add HTML that
third-party integrations require. Every example works in a site created by
`cress site init` once you add the files it names.

## Before you customize

Create a site and start preview as described in the [user guide](USER.md),
so you see each change after saving:

```sh
cress site preview --port 0
```

Pick a theme first. The [themes overview](THEMES.md) compares the built-in
themes. Brand settings work with all of them. Custom CSS may depend on the
theme, so switching themes later can mean revising it.

All settings below go in `cress.toml`. Files under `static/` are published
at the same path without the `static` prefix: `static/images/logo.svg`
becomes `/images/logo.svg`.

## Brand color, logo, and favicon

Replace the placeholder files in `static/images/` with your own, then set
`[brand]`:

```toml
[brand]
color = "#8a3b12"
favicon = "/images/favicon.svg"

[brand.logo]
src = "/images/logo.svg"
alt = ""
```

- `color` is the accent for links and buttons, written as `#` and six hex
  digits. Cress warns when it has less than 4.5:1 contrast against white,
  because links become hard to read. Check the result in your theme too.
- `favicon` is the browser tab icon. SVG and PNG both work.
- `[brand.logo]` shows an image beside the site title. Square or round
  artwork fits best. Leave `alt` empty while the site title is shown, so
  screen readers don't announce the name twice. Both `src` and `alt` are
  required.

Remove `favicon` or the `[brand.logo]` table to show neither.

## Fonts

Built-in themes use your system's fonts unless you add your own. To use
another font, save it as a WOFF2 file under `static/fonts/`, then set its
role:

```toml
[brand.fonts]
heading = "static/fonts/heading.woff2"
body = "static/fonts/body.woff2"
```

Use any WOFF2 font whose license allows use on websites. Set only `heading`
or only `body` to change one role. Cress publishes the files with your site,
so visitors' browsers don't contact a font service. Remote font URLs are not
supported.

Prefer variable fonts. One variable file contains every weight, so headings
and bold text look as the designer intended. A single-weight file also
works, but browsers then imitate bold text by thickening the letters.

While a font loads, and if it fails to load, the theme's own fonts are shown
instead.

## Custom CSS

Use `[brand]` when it covers the change. For anything else, add your own
stylesheet. Save this as `static/css/overrides.css`:

```css
:root {
  --content-width: 60rem;
  --syntax-keyword: #6f42c1;
  --syntax-string: #0a6b35;
  --syntax-comment: #5c5c5c;
}

h1 {
  letter-spacing: -0.02em;
}
```

Then list it in `cress.toml`:

```toml
[styles]
custom = ["static/css/overrides.css"]
```

The example widens the page and changes the colors of highlighted code. All
built-in themes define these variables in their own stylesheets. Other
themes may use different names, so check a theme's stylesheet before
overriding it.

Cress links your stylesheets after the theme and brand styles, in the order
listed, so your rules win when they are equally specific. It publishes the
files unchanged: no preprocessing, minifying, or merging. URLs inside your CSS
are not adjusted for `[site] path`, so prefer relative URLs such as
`url("../images/pattern.svg")`.

Your CSS applies to every page. Cress has no setting for page-specific
styles. Rules that rely on a theme's class names, such as `.landing`, can
break when the theme changes.

## Snippets

Some integrations require HTML in every page, such as a verification tag or
a statistics script. Save each fragment as its own file outside `static/`,
`themes/`, `public/`, and `.cress/`, for example in a `snippets/` folder.

This fragment lets profile pages that support `rel="me"`, such as Mastodon,
confirm that the site belongs to you. Save it as `snippets/profile.html`:

```html
<link rel="me" href="https://social.example/@yourname">
```

This fragment loads a statistics script. Save it as `snippets/stats.html`
and replace the address with the one your provider gives you:

```html
<script defer src="https://stats.example.org/script.js"></script>
```

List them by where they belong in the page:

```toml
[snippets]
head = ["snippets/profile.html"]
body_end = ["snippets/stats.html"]
```

`head` fragments go at the end of each page's `<head>`, after the
stylesheets. `body_end` fragments go just before `</body>`. Cress inserts
each group in the listed order. It doesn't publish the files separately.

Snippets are trusted HTML. Cress inserts them as written and doesn't check
or clean them. It never runs them, but visitors' browsers do, and scripts
may send visitor data to other services. You decide whether that needs
consent or a privacy notice for your site.

Preview leaves snippets out, so trying your site doesn't load third-party
scripts or count as a visit. To check snippets in preview, start it with:

```sh
cress site preview --include-snippets --port 0
```

## Put it together

A café that uses its own fonts, one stylesheet, and a statistics script has
these files:

```text
my-cafe/
├── cress.toml
├── snippets/
│   └── stats.html
└── static/
    ├── css/
    │   └── overrides.css
    ├── fonts/
    │   ├── heading.woff2
    │   └── body.woff2
    └── images/
        ├── favicon.svg
        └── logo.svg
```

And these settings in `cress.toml`:

```toml
[brand]
color = "#8a3b12"
favicon = "/images/favicon.svg"

[brand.fonts]
heading = "static/fonts/heading.woff2"
body = "static/fonts/body.woff2"

[brand.logo]
src = "/images/logo.svg"
alt = ""

[snippets]
body_end = ["snippets/stats.html"]

[styles]
custom = ["static/css/overrides.css"]
```

## Troubleshooting

Most errors name the setting and the file. Common causes:

- `brand.fonts.heading` or `brand.fonts.body`: the path must start with
  `static/fonts/`, end in `.woff2`, and name an existing file.
- `styles.custom`: each path must start with `static/` and name an existing
  file.
- `snippets.head` or `snippets.body_end`: the file must be outside `static/`,
  `themes/`, `public/`, and `.cress/`, and saved as UTF-8 text.
- `brand.color`: write six hex digits after `#`, such as `#8a3b12`. Three-digit
  colors and color names are not accepted.

If a snippet doesn't appear in preview, restart preview with
`--include-snippets`. If a CSS rule has no effect, check in your browser's
developer tools whether a more specific theme rule wins.

## Next steps

- [Hosting guide](HOSTING.md): publish your customized site.
- [Theme developer guide](THEME-DEVELOPMENT.md): build a theme when CSS
  overrides are not enough.
- [User guide](USER.md): navigation, pages, and everyday tasks.
