package content

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"strings"
	"unicode"
)

var redirectTemplate = template.Must(template.New("redirect").Parse(`<!doctype html>
<html lang="{{.Language}}">
<head>
<meta charset="utf-8">
<title>{{.Title}}</title>
<meta http-equiv="refresh" content="0; url={{.URL}}">
{{- with .Canonical}}
<link rel="canonical" href="{{.}}">
{{- end}}
</head>
<body>
<p><a href="{{.URL}}">{{.Title}}</a></p>
</body>
</html>
`))

// readAliases returns the output destinations of a page's former addresses.
func (input fields) readAliases() ([]string, error) {
	value, exists := input.values["aliases"]
	if !exists {
		return nil, nil
	}
	values, ok := value.([]any)
	if !ok {
		return nil, input.invalidField("aliases", "must be an array of paths such as /old-page/")
	}
	var destinations []string
	for index, value := range values {
		alias, _ := value.(string)
		destination, ok := aliasDestination(alias)
		if !ok {
			return nil, input.invalidField(fmt.Sprintf("aliases[%d]", index),
				"must be a path such as /old-page/, without . or .. segments, .html names, ?, #, %, or backslashes")
		}
		destinations = append(destinations, destination)
	}
	return destinations, nil
}

func aliasDestination(alias string) (string, bool) {
	if len(alias) < 3 || alias[0] != '/' || alias[len(alias)-1] != '/' ||
		strings.ContainsAny(alias, "?#%\\") || strings.ContainsFunc(alias, unicode.IsControl) {
		return "", false
	}
	directory := alias[1 : len(alias)-1]
	if directory == "." || !fs.ValidPath(directory) {
		return "", false
	}
	for segment := range strings.SplitSeq(directory, "/") {
		if strings.EqualFold(path.Ext(segment), ".html") {
			return "", false
		}
	}
	return path.Join(directory, "index.html"), true
}

// prepareRedirects forwards former addresses of visible pages. Output
// validation rejects destinations that another file already claims.
func prepareRedirects(pages []Page, config Config) ([]Asset, error) {
	var files []Asset
	for _, item := range pages {
		if len(item.aliases) == 0 || (item.Draft && !config.IncludeDrafts) {
			continue
		}
		var document bytes.Buffer
		if err := redirectTemplate.Execute(&document, struct{ Language, Title, URL, Canonical string }{
			config.Site.Language, item.Data.Title, item.Data.URL, item.Data.Canonical,
		}); err != nil {
			return nil, fmt.Errorf("%s: render redirect: %w", item.Source, err)
		}
		for _, destination := range item.aliases {
			files = append(files, Asset{
				Source:      item.Source + " alias /" + path.Dir(destination) + "/",
				Destination: destination,
				Data:        document.Bytes(),
			})
		}
	}
	return files, nil
}
