package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/query"

	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const pictureSuffix = "-image-preview-128.jpg"

var errPasswordLimited = errors.New("too many wrong passwords: try again in 15 minutes")

var errWrongPassword = errors.New("the current password is wrong")

func (gallery *Gallery) accountRoutes() map[string]http.Handler {
	return map[string]http.Handler{
		"/auth": methods(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			redirect(writer, "auth/")
		}), http.MethodGet, http.MethodHead),
		"/auth/{$}": methods(
			http.HandlerFunc(gallery.handleAccount), http.MethodGet, http.MethodHead,
		),
		"/auth/account": methods(
			http.HandlerFunc(gallery.handleAccountSave), http.MethodPost,
		),
		"/auth/password": methods(
			http.HandlerFunc(gallery.handlePasswordSave), http.MethodPost,
		),
		"/auth/follow": methods(
			http.HandlerFunc(gallery.handleFollow), http.MethodPost,
		),
		"/auth/": http.NotFoundHandler(),
	}
}

func (gallery *Gallery) signedIn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if _, found := gallery.requestUser(request); !found || gallery.isShareUser(request) {
			writeError(writer, http.StatusForbidden, "Only a signed-in user may open this page")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (gallery *Gallery) isShareUser(request *http.Request) bool {
	user, found := gallery.requestUser(request)
	return found && user.Share != ""
}

// requestUser is the account behind request. A visitor without one has the
// filter of the public.
func (gallery *Gallery) requestUser(request *http.Request) (userConfig, bool) {
	username := server.RequestUser(request.Context())
	users := gallery.accessFor(request).users
	index := userIndex(users, username)
	if username == "" || index < 0 {
		return userConfig{Filter: gallery.config.publicFilter()}, false
	}
	return users[index], true
}

func (gallery *Gallery) pictureName(request *http.Request, id string) (string, error) {
	generation := gallery.snapshot()
	if generation == nil || generation.byID[id] == nil {
		return "", nil
	}
	shown, err := gallery.visibility(request, generation, []string{id})
	if err != nil || !shown(id) {
		return "", err
	}
	return picturePreview(generation.byID[id]), nil
}

func picturePreview(entry *query.Entry) string {
	if stringValue(entry.Fields["type"], "") != "image" {
		return ""
	}
	for _, preview := range stringValues(entry.Fields["previews"]) {
		if strings.HasSuffix(preview, pictureSuffix) {
			return preview
		}
	}
	return ""
}

type webappUser struct {
	Username  string   `json:"username"`
	Name      string   `json:"name,omitempty"`
	Picture   string   `json:"picture,omitempty"`
	Follows   []string `json:"follows,omitempty"`
	Admin     bool     `json:"admin,omitempty"`
	Move      bool     `json:"move,omitempty"`
	TrashDays int      `json:"trashDays,omitempty"`
}

func (gallery *Gallery) webappUser(request *http.Request) (*webappUser, error) {
	user, found := gallery.requestUser(request)
	if !found {
		return nil, nil
	}
	picture, err := gallery.pictureName(request, user.Picture)
	if err != nil {
		return nil, err
	}
	account := &webappUser{
		Username: user.Username, Name: user.Name, Picture: picture,
		Follows: user.Follows, Admin: user.Admin,
		Move: gallery.canMove(request),
	}
	if account.Move {
		account.TrashDays = trashDays
	}
	return account, nil
}

func (gallery *Gallery) handleAccount(writer http.ResponseWriter, request *http.Request) {
	gallery.renderAccount(writer, request, http.StatusOK, "", request.URL.Query().Get("picture"))
}

func (gallery *Gallery) handleAccountSave(writer http.ResponseWriter, request *http.Request) {
	if err := parseForm(writer, request); err != nil {
		gallery.renderAccount(writer, request, http.StatusBadRequest, err.Error(), "")
		return
	}
	user, _ := gallery.requestUser(request)
	name := strings.TrimSpace(request.PostFormValue("name"))
	picture := strings.TrimSpace(request.PostFormValue("picture"))
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		index := userIndex(users, user.Username)
		if index < 0 || users[index].Share != "" {
			return nil, errors.New("this account cannot have a name or a picture")
		}
		if request.PostForm.Has("picture") {
			if picture != "" {
				ctx := context.WithValue(request.Context(), accessKey{}, gallery.access())
				preview, err := gallery.pictureName(request.WithContext(ctx), picture)
				if err != nil {
					return nil, err
				}
				if preview == "" {
					return nil, errors.New("this photo cannot be your picture, choose another one")
				}
			}
			users[index].Picture = picture
		}
		if request.PostForm.Has("name") {
			users[index].Name = name
		}
		return users, nil
	})
	if err != nil {
		gallery.renderAccount(writer, request, http.StatusBadRequest, err.Error(), "")
		return
	}
	redirect(writer, "./")
}

func (gallery *Gallery) handleFollow(writer http.ResponseWriter, request *http.Request) {
	if err := parseForm(writer, request); err != nil {
		writeError(writer, http.StatusBadRequest, sentence(err.Error()))
		return
	}
	user, _ := gallery.requestUser(request)
	name := request.PostFormValue("user")
	show := request.PostFormValue("show") != ""
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		target := userIndex(users, name)
		if target < 0 || users[target].Share != "" || name == user.Username {
			return nil, errors.New("this user is no longer here")
		}
		index := userIndex(users, user.Username)
		if index < 0 {
			return nil, errors.New("your account no longer exists")
		}
		follows := slices.Clone(users[index].Follows)
		if show {
			if !slices.Contains(follows, name) {
				follows = append(follows, name)
			}
		} else {
			follows = slices.DeleteFunc(follows, func(followed string) bool {
				return followed == name
			})
		}
		users[index].Follows = follows
		return users, nil
	})
	if err != nil {
		writeError(writer, http.StatusBadRequest, sentence(err.Error()))
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (gallery *Gallery) handlePasswordSave(writer http.ResponseWriter, request *http.Request) {
	if err := parseForm(writer, request); err != nil {
		gallery.renderAccount(writer, request, http.StatusBadRequest, err.Error(), "")
		return
	}
	user, _ := gallery.requestUser(request)
	address := server.ClientIP(
		request.RemoteAddr, request.Header.Values("X-Forwarded-For"), gallery.trusted,
	)
	current := request.PostFormValue("current")
	secret := request.PostFormValue("password")
	if secret == "" {
		gallery.renderAccount(writer, request, http.StatusBadRequest, "enter a new password", "")
		return
	}
	signedInBySession := gallery.sessionUser(request) != ""
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		index := userIndex(users, user.Username)
		if index < 0 {
			return nil, errors.New("your account no longer exists")
		}
		stored := users[index].Password
		if stored != "" {
			if !gallery.guesses.Allow(user.Username, address) {
				return nil, errPasswordLimited
			}
			if !server.PasswordMatches(stored, current) {
				return nil, errWrongPassword
			}
			gallery.guesses.Forget(user.Username, address)
		}
		users[index].Password = server.HashPassword(secret)
		return users, nil
	})
	if errors.Is(err, errPasswordLimited) {
		gallery.renderAccount(writer, request, http.StatusTooManyRequests, err.Error(), "")
		return
	}
	if errors.Is(err, errWrongPassword) {
		gallery.renderAccount(writer, request, http.StatusForbidden, err.Error(), "")
		return
	}
	if err != nil {
		gallery.renderAccount(writer, request, http.StatusBadRequest, err.Error(), "")
		return
	}
	if signedInBySession {
		gallery.startSession(writer, user.Username)
	}
	redirect(writer, "./")
}

func (gallery *Gallery) renderAccount(
	writer http.ResponseWriter, request *http.Request, status int, message, picture string,
) {
	data, err := gallery.accountData(request, picture)
	if err == nil {
		data.Error = sentence(message)
		err = pages.Account(writer, status, data)
	}
	if err != nil {
		gallery.failAccount(writer, err)
	}
}

func (gallery *Gallery) failAccount(writer http.ResponseWriter, err error) {
	gallery.errorf("Failed to serve the account page: %s", server.ErrorChain(err))
	writeError(writer, http.StatusInternalServerError,
		"Failed to serve the account page. Please see server logs for details")
}

func (gallery *Gallery) accountData(request *http.Request, picture string) (pages.AccountData, error) {
	user, _ := gallery.requestUser(request)
	data := pages.AccountData{
		AssetBase:   gallery.publicBase(),
		Username:    user.Username,
		Name:        user.Name,
		HasPicture:  user.Picture != "",
		HasPassword: user.Password != "",
		Admin:       user.Admin,
		SignOut:     gallery.sessionUser(request) != "",
		Links:       gallery.links(user),
	}
	if data.SignOut {
		data.PasskeyHost = gallery.passkeyHost()
	}
	preview, err := gallery.pictureName(request, user.Picture)
	if err != nil {
		return data, err
	}
	if preview != "" {
		data.Preview = "../files/" + preview
	}
	if picture != "" {
		preview, err := gallery.pictureName(request, picture)
		if err != nil {
			return data, err
		}
		if preview != "" {
			data.Proposed = pages.AccountPicture{ID: picture, Preview: "../files/" + preview}
		}
	}
	data.Picking = request.URL.Query().Get("pick") == "1"
	if !data.Picking {
		return data, nil
	}
	err = gallery.accountPictures(request, &data)
	return data, err
}

func (gallery *Gallery) accountPictures(request *http.Request, data *pages.AccountData) error {
	const pageSize = 24
	generation := gallery.snapshot()
	if generation == nil {
		return nil
	}
	result, err := gallery.executeQuery(request, generation.entries, "", true)
	if err != nil {
		return err
	}
	var pictures []pages.AccountPicture
	for _, entry := range result.Entries {
		if preview := picturePreview(entry); preview != "" {
			label := "Choose picture " + strconv.Itoa(len(pictures)+1)
			if date := stringValue(entry.Fields["date"], ""); len(date) >= 10 {
				label += ", " + date[:10]
			}
			pictures = append(pictures, pages.AccountPicture{ID: entryID(entry), Preview: "../files/" + preview, Label: label})
		}
	}
	offset, _ := strconv.Atoi(request.URL.Query().Get("offset"))
	offset = min(max(offset, 0), len(pictures))
	end := min(offset+pageSize, len(pictures))
	data.Pictures = pictures[offset:end]
	if offset > 0 {
		data.Previous = "?pick=1&offset=" + strconv.Itoa(max(offset-pageSize, 0))
	}
	if end < len(pictures) {
		data.Next = "?pick=1&offset=" + strconv.Itoa(end)
	}
	return nil
}
