package webterm

import "embed"

//go:embed index.html static/app.js static/app.css favicon.png
var files embed.FS

var assets = map[string]struct {
	contentType string
	body        []byte
}{
	"/app.js":      {"text/javascript; charset=utf-8", mustRead("static/app.js")},
	"/app.css":     {"text/css; charset=utf-8", mustRead("static/app.css")},
	"/favicon.png": {"image/png", mustRead("favicon.png")},
}

func mustRead(name string) []byte {
	b, err := files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return b
}
