package content

import (
	"encoding/hex"
	"fmt"
	"io/fs"
	"math"
	"path"
	"strings"
	"unicode"

	"github.com/cozybadgerde/cress/internal/page"
)

func (input fields) readBrand(prefix string) (page.Brand, FontSources, error) {
	var brand page.Brand
	var sources FontSources
	table, err := input.readTable("brand")
	if err != nil {
		return brand, sources, err
	}
	table.warnUnknown("color", "logo", "favicon", "fonts")
	brand.Color, err = table.readString("color", "")
	if err != nil {
		return brand, sources, err
	}
	if _, exists := table.values["color"]; exists {
		if len(brand.Color) != 7 || brand.Color[0] != '#' {
			return brand, sources, table.invalidField("color", "must be a six-digit #RRGGBB color")
		}
		rgb, err := hex.DecodeString(brand.Color[1:])
		if err != nil {
			return brand, sources, table.invalidField("color", "must be a six-digit #RRGGBB color")
		}
		if ratio := contrastWithWhite(rgb); ratio < 4.5 {
			*input.warnings = append(*input.warnings, fmt.Sprintf(
				"%s: %scolor %s has contrast %.2f:1 against white (below 4.5:1); this reference comparison does not assess the selected theme; check contrast against its actual text and background colors",
				input.source, table.prefix, brand.Color, ratio))
		}
	}
	if _, exists := table.values["favicon"]; exists {
		value, err := table.readString("favicon", "")
		if err != nil {
			return brand, sources, err
		}
		brand.Favicon, err = ResolveURL(value, prefix)
		if err != nil {
			return brand, sources, table.invalidField("favicon", err.Error())
		}
	}
	fonts, err := table.readTable("fonts")
	if err != nil {
		return brand, sources, err
	}
	fonts.warnUnknown("heading", "body")
	sources.Heading, err = readFontSource(fonts, "heading")
	if err != nil {
		return brand, sources, err
	}
	sources.Body, err = readFontSource(fonts, "body")
	if err != nil {
		return brand, sources, err
	}
	if _, exists := table.values["logo"]; exists {
		logo, err := table.readTable("logo")
		if err != nil {
			return brand, sources, err
		}
		logo.warnUnknown("src", "alt")
		for _, required := range []string{"src", "alt"} {
			if _, exists := logo.values[required]; !exists {
				return brand, sources, logo.invalidField(required, "is required")
			}
		}
		src, err := logo.readString("src", "")
		if err != nil {
			return brand, sources, err
		}
		url, err := ResolveURL(src, prefix)
		if err != nil {
			return brand, sources, logo.invalidField("src", err.Error())
		}
		alt, err := logo.readString("alt", "")
		if err != nil {
			return brand, sources, err
		}
		brand.Logo = &page.Image{URL: url, Alt: alt}
	}
	return brand, sources, nil
}

func readFontSource(input fields, key string) (string, error) {
	if _, exists := input.values[key]; !exists {
		return "", nil
	}
	value, err := input.readString(key, "")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return "", input.invalidField(key, "must be a nonempty string")
	}
	if !fs.ValidPath(value) || !strings.HasPrefix(value, "static/fonts/") ||
		strings.ContainsAny(value, `\?#`) || strings.IndexFunc(value, unicode.IsControl) >= 0 ||
		path.Ext(value) != ".woff2" {
		return "", input.invalidField(key, "must be a site-root-relative .woff2 path under static/fonts/")
	}
	return value, nil
}

func resolveBrandFonts(sources FontSources, files map[string]reference) (page.Fonts, error) {
	var fonts page.Fonts
	for _, font := range []struct {
		name   string
		source string
		target *string
	}{
		{name: "heading", source: sources.Heading, target: &fonts.Heading},
		{name: "body", source: sources.Body, target: &fonts.Body},
	} {
		if font.source == "" {
			continue
		}
		asset, exists := files[font.source]
		if !exists {
			return page.Fonts{}, fmt.Errorf("cress.toml: brand.fonts.%s: %q is not a published file under static/fonts", font.name, font.source)
		}
		*font.target = asset.url
	}
	return fonts, nil
}

// contrastWithWhite returns the WCAG 2 contrast ratio of an sRGB color against white.
func contrastWithWhite(rgb []byte) float64 {
	linear := func(component byte) float64 {
		channel := float64(component) / 255
		if channel <= 0.04045 {
			return channel / 12.92
		}
		return math.Pow((channel+0.055)/1.055, 2.4)
	}
	luminance := .2126*linear(rgb[0]) + .7152*linear(rgb[1]) + .0722*linear(rgb[2])
	return 1.05 / (luminance + .05)
}
