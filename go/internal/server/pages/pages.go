// Package pages renders the server's own HTML pages: forms only, no script.
package pages

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"
)

//go:embed *.html
var files embed.FS

var admin = template.Must(template.ParseFS(files, "base.html", "admin.html"))

// AdminData is what the admin page shows. Columns names the users of the
// who-sees-what table, anonymous last, and Span is the table's width in cells.
type AdminData struct {
	Editable bool
	Error    string
	Users    []AdminUser
	Columns  []string
	Span     int
	Groups   []AdminGroup
}

type AdminUser struct {
	Username     string
	Filter       string
	Admin        bool
	Count        int
	CannotSignIn bool
}

// AdminGroup is one kind of row of the table; Omitted counts the rows left out.
type AdminGroup struct {
	Title   string
	Rows    []AdminRow
	Omitted int
}

type AdminRow struct {
	Label  string
	Counts []int
}

// Admin writes the admin page with status. The page is built whole first, so
// a template error, the only error, leaves the response untouched.
func Admin(writer http.ResponseWriter, status int, data AdminData) error {
	var page bytes.Buffer
	if err := admin.ExecuteTemplate(&page, "base", data); err != nil {
		return err
	}
	header := writer.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Security-Policy",
		"default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; "+
			"base-uri 'none'; frame-ancestors 'none'")
	writer.WriteHeader(status)
	// a failed write is the client's gone
	_, _ = writer.Write(page.Bytes())
	return nil
}
