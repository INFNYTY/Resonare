package main

import (
	"embed"
	"io/fs"
)

//go:embed all:admindist
var adminDistFS embed.FS

func embeddedAdminUI() fs.FS {
	sub, err := fs.Sub(adminDistFS, "admindist")
	if err != nil {
		return nil
	}
	return sub
}