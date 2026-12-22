package main

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const pictureSuffix = "-image-preview-128.jpg"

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

func (gallery *Gallery) requestUser(request *http.Request) (userConfig, bool) {
	username, _ := server.RequestUser(request.Context())
	users := gallery.accessFor(request).users
	index := userIndex(users, username)
	if username == "" || index < 0 {
		return userConfig{}, false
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
	for _, preview := range stringValues(generation.byID[id].Fields["previews"]) {
		if strings.HasSuffix(preview, pictureSuffix) {
			return preview, nil
		}
	}
	return "", nil
}

type webappUser struct {
	Username string   `json:"username"`
	Name     string   `json:"name,omitempty"`
	Picture  string   `json:"picture,omitempty"`
	Follows  []string `json:"follows,omitempty"`
	Admin    bool     `json:"admin,omitempty"`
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
	return &webappUser{
		Username: user.Username, Name: user.Name, Picture: picture,
		Follows: user.Follows, Admin: user.Admin,
	}, nil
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
	if picture != "" {
		preview, err := gallery.pictureName(request, picture)
		if err != nil {
			gallery.failAccount(writer, err)
			return
		}
		if preview == "" {
			gallery.renderAccount(writer, request, http.StatusBadRequest,
				"that photo is not one you can use as your picture", "")
			return
		}
	}
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		index := userIndex(users, user.Username)
		if index < 0 {
			return nil, errors.New("this user is gone")
		}
		users[index].Name = name
		users[index].Picture = picture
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
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	user, _ := gallery.requestUser(request)
	name := request.PostFormValue("user")
	show := request.PostFormValue("show") != ""
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		target := userIndex(users, name)
		if target < 0 || users[target].Share != "" || name == user.Username {
			return nil, errors.New("choose another listed user")
		}
		index := userIndex(users, user.Username)
		if index < 0 {
			return nil, errors.New("this user is gone")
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
		writeError(writer, http.StatusBadRequest, err.Error())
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
	if gallery.guesses.IsLimited(user.Username, address) {
		gallery.renderAccount(
			writer, request, http.StatusTooManyRequests,
			"too many wrong passwords: try again in 15 minutes", "",
		)
		return
	}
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
			return nil, errors.New("this user is gone")
		}
		stored := users[index].Password
		if stored != "" && !server.PasswordMatches(stored, current) {
			return nil, errWrongPassword
		}
		users[index].Password = server.HashPassword(secret)
		return users, nil
	})
	if errors.Is(err, errWrongPassword) {
		if !gallery.guesses.Fail(user.Username, address) {
			gallery.renderAccount(writer, request, http.StatusTooManyRequests,
				"too many wrong passwords: try again in 15 minutes", "")
			return
		}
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
		data.Error = message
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
		Editable:    gallery.config.usersFile() != "",
		Username:    user.Username,
		Name:        user.Name,
		HasPassword: user.Password != "",
		Admin:       user.Admin,
		SignOut:     gallery.sessionUser(request) != "",
		Links:       gallery.links(user),
	}
	for _, id := range []string{picture, user.Picture} {
		preview, err := gallery.pictureName(request, id)
		if err != nil {
			return data, err
		}
		if preview != "" {
			data.Picture, data.Preview = id, "../files/"+preview
			break
		}
	}
	return data, nil
}
