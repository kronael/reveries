// Package pages renders the server's own HTML pages: forms, and one script for passkeys.
package pages

import (
	"bytes"
	"cmp"
	"embed"
	"html/template"
	"net/http"
	"net/url"
	"slices"
)

//go:embed *.html
var files embed.FS

//go:embed passkey.js
var passkeyScript []byte

var (
	about   = template.Must(template.ParseFS(files, "base.html", "about.html"))
	admin   = template.Must(template.ParseFS(files, "base.html", "admin.html"))
	account = template.Must(template.ParseFS(files, "base.html", "account.html"))
	signIn  = template.Must(template.ParseFS(files, "base.html", "sign-in.html"))
	noUser  = template.Must(template.ParseFS(files, "base.html", "no-user.html"))
	photo   = template.Must(template.ParseFS(files, "base.html", "photo.html"))
	invite  = template.Must(template.ParseFS(files, "base.html", "invite.html"))
	denied  = template.Must(template.ParseFS(files, "base.html", "denied.html"))
)

type AboutData struct {
	AssetBase string
	Version   string
	Commit    string
	Built     string
}

func About(writer http.ResponseWriter, data AboutData) error {
	return render(writer, http.StatusOK, about, data)
}

// PhotoData is what the public page of one shared photo shows. URL is its full
// address, for link previews, and Path the address relative to the page.
type PhotoData struct {
	AssetBase string
	URL       string
	Path      string
	Date      string
	Width     string
	Height    string
	Video     bool
}

// Photo writes the page of a photo link.
func Photo(writer http.ResponseWriter, data PhotoData) error {
	return render(writer, http.StatusOK, photo, data)
}

// SignInData holds the password and provider sign-in form data.
type SignInData struct {
	AssetBase string
	Return    string
	Next      string
	Invite    string
	Error     string
	Providers []SignInProvider
	// PasskeyHost is the host whose pages offer passkeys, empty without them.
	PasskeyHost string
	// Returning is set for a sign-in link: the invited person has an account.
	Returning bool
	// Member is where a person with an account signs in and keeps the invite.
	Member string
}

// InviteData is what a signed-in user sees of an invite: Photos names the
// photos it adds, if any, and Admin says that it adds admin rights.
type InviteData struct {
	AssetBase string
	Invite    string
	Name      string
	Photos    string
	Admin     bool
}

// Invite writes the page that adds an invite to an account, built whole like Admin.
func Invite(writer http.ResponseWriter, status int, data InviteData) error {
	return render(writer, status, invite, data)
}

// PasskeyScript writes the script behind the passkey forms.
func PasskeyScript(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-cache")
	// a failed write is the client's gone
	_, _ = writer.Write(passkeyScript)
}

type SignInProvider struct {
	Label string
	Href  string
}

// NoUserData is what the page for an account no user is linked to shows.
type NoUserData struct {
	AssetBase string
	Provider  string
	ID        string
	SignIn    string
}

// Link is one sign-in provider on a user: its key in the users file, its
// name for people, and whether the user has an id there.
type Link struct {
	Name   string
	Label  string
	Linked bool
}

// AdminData is what the admin page shows. Columns names the users of the
// who-sees-what table, anonymous last, and Span is the table's width in cells.
// Base is the relative path from the request to the admin pages. Notice is the result of the last change,
// and Form holds the answers of a refused form.
type AdminData struct {
	AssetBase       string
	Notice          string
	Error           string
	Base            string
	Users           []AdminUser
	Columns         []string
	Span            int
	Groups          []AdminGroup
	Invites         []AdminInvite
	CanCreateInvite bool
	JoinURL         string
	Form            url.Values
	View            string
	Section         string
	Title           string
	Parent          string
	ParentPath      string
	Count           int
	User            *AdminUser
	Invite          *AdminInvite
	Links           []AdminPhotoLink
	Link            *AdminPhotoLink
}

// Show selects the page: a list, the access table, a create form, or the user
// or invite called name. It reports false when there is none of that name.
func (data *AdminData) Show(view, name string) bool {
	data.View, data.Section = view, view
	switch view {
	case "users":
		data.Title, data.Count = "Users", len(data.Users)
	case "invites":
		data.Title, data.Count = "Invites", len(data.Invites)
	case "links":
		data.Title, data.Count = "Links", len(data.Links)
	case "link":
		index := slices.IndexFunc(data.Links, func(link AdminPhotoLink) bool { return link.Name == name })
		if index < 0 {
			return false
		}
		data.Section, data.Parent, data.ParentPath = "links", "Links", "links"
		data.Link, data.Title = &data.Links[index], data.Links[index].Title
	case "access":
		data.Title = "Who sees what"
	case "user", "create-user":
		data.Section, data.Parent, data.ParentPath = "users", "Users", ""
		data.Title = "Create user"
		if view == "user" {
			index := slices.IndexFunc(data.Users, func(user AdminUser) bool { return user.Username == name })
			if index < 0 {
				return false
			}
			data.User, data.Title = &data.Users[index], cmp.Or(data.Users[index].Name, name)
		}
	case "invite", "create-invite":
		data.Section, data.Parent, data.ParentPath = "invites", "Invites", "invites"
		data.Title = "Create invite"
		if view == "invite" {
			index := slices.IndexFunc(data.Invites, func(invite AdminInvite) bool { return invite.Token == name })
			if index < 0 {
				return false
			}
			data.Invite, data.Title = &data.Invites[index], name
		}
	}
	return true
}

type AdminPhotoLink struct {
	Name    string
	Title   string
	Path    string
	URL     string
	Photo   string
	User    string
	Status  string
	Expires string
}

type AdminInvite struct {
	Token   string
	Path    string
	Link    string
	Email   string
	Photos  string
	Filter  string
	Expires string
	Status  string
	Uses    string
	Admin   bool
	User    string
}

type AdminUser struct {
	Username  string
	Path      string
	Name      string
	Filter    string
	Admin     bool
	Access    string
	SignIn    string
	Links     []Link
	CanShare  bool
	ShareLink string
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

type AccountPicture struct {
	ID      string
	Preview string
	Label   string
}

type AccountData struct {
	AssetBase   string
	Error       string
	Username    string
	Name        string
	Proposed    AccountPicture
	Picking     bool
	Pictures    []AccountPicture
	Previous    string
	Next        string
	Preview     string
	HasPicture  bool
	HasPassword bool
	Admin       bool
	SignOut     bool
	Links       []Link
	PasskeyHost string
}

// Admin writes the admin page with status. The page is built whole first, so
// a template error, the only error, leaves the response untouched.
func Admin(writer http.ResponseWriter, status int, data AdminData) error {
	return render(writer, status, admin, data)
}

// Account writes the account page with status, built whole like Admin.
func Account(writer http.ResponseWriter, status int, data AccountData) error {
	return render(writer, status, account, data)
}

// SignIn writes the sign-in page with status, built whole like Admin.
func SignIn(writer http.ResponseWriter, status int, data SignInData) error {
	return render(writer, status, signIn, data)
}

// NoUser writes the page for an account no user is linked to, built whole
// like Admin.
func NoUser(writer http.ResponseWriter, status int, data NoUserData) error {
	return render(writer, status, noUser, data)
}

// DeniedData is what the page for a refused request shows: the Title, an
// optional Hint on what to do next, and an optional Back link to the gallery.
type DeniedData struct {
	AssetBase string
	Title     string
	Hint      string
	Back      string
}

// Denied writes the page for a refused request, built whole like Admin.
func Denied(writer http.ResponseWriter, status int, data DeniedData) error {
	return render(writer, status, denied, data)
}

func render(
	writer http.ResponseWriter, status int, page *template.Template, data any,
) error {
	var body bytes.Buffer
	if err := page.ExecuteTemplate(&body, "base", data); err != nil {
		return err
	}
	header := writer.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Security-Policy",
		"default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self'; media-src 'self'; "+
			"form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	writer.WriteHeader(status)
	// a failed write is the client's gone
	_, _ = writer.Write(body.Bytes())
	return nil
}
