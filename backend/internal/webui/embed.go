// Package webui embeds the built React app into the Go binary.
//
// `npm run build` in /web writes its output into ./dist. At compile time
// go:embed copies those files into the executable, so the deployed server
// is a single file that serves both the API and the frontend.
package webui

import (
	"embed"
	"io/fs"
)

// "all:" also includes dotfiles, so the committed dist/.gitkeep keeps this
// compiling on a fresh clone before the frontend has ever been built.
//
//go:embed all:dist
var files embed.FS

// Dist returns the built frontend with "dist/" stripped from the paths,
// so "index.html" rather than "dist/index.html".
func Dist() fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		// Only possible if the embed directive above is wrong — a programming error.
		panic(err)
	}
	return sub
}
