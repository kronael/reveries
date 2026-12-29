package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/kronael/reveries/go/internal/server"
)

const (
	passkeyCookie = "reveries_passkey"
	passkeyLife   = 5 * time.Minute
)

var errPasskeyExpired = errors.New("this took too long, try again")

// passkeyConfig is one passkey of a user: its id and public key. Synced says
// that the device may copy it to others, which never changes for a passkey.
type passkeyConfig struct {
	ID     string `json:"id" yaml:"id"`
	Key    string `json:"key" yaml:"key"`
	Synced bool   `json:"synced" yaml:"synced,omitempty"`
}

// passkeyUser is a user as the passkey library asks for it. The device keeps
// the username and hands it back at the sign-in.
type passkeyUser struct{ userConfig }

func (user passkeyUser) WebAuthnID() []byte { return []byte(user.Username) }

func (user passkeyUser) WebAuthnName() string {
	if user.Name != "" {
		return user.Name
	}
	return user.Username
}

func (user passkeyUser) WebAuthnDisplayName() string { return user.WebAuthnName() }

func (user passkeyUser) WebAuthnCredentials() []webauthn.Credential {
	credentials := make([]webauthn.Credential, len(user.Passkeys))
	for index, passkey := range user.Passkeys {
		// a damaged entry matches no device
		id, _ := base64.RawURLEncoding.DecodeString(passkey.ID)
		key, _ := base64.RawURLEncoding.DecodeString(passkey.Key)
		credentials[index] = webauthn.Credential{
			ID: id, PublicKey: key, Flags: webauthn.CredentialFlags{BackupEligible: passkey.Synced},
		}
	}
	return credentials
}

// pendingPasskey is what the signed cookie remembers between the two requests.
// User is empty for a sign-in.
type pendingPasskey struct {
	Session webauthn.SessionData `json:"session"`
	Invite  string               `json:"invite,omitempty"`
	User    string               `json:"user,omitempty"`
	Name    string               `json:"name,omitempty"`
}

// newPasskeys is nil where no browser offers passkeys: without a users file,
// and without a public https address of a domain or localhost. An IP address
// and a bare machine name are neither.
func newPasskeys(config *galleryConfig) (*webauthn.WebAuthn, error) {
	// validated at load
	address, _ := url.Parse(config.Server.PublicURL)
	host := address.Hostname()
	isDomain := host == "localhost" || strings.Contains(host, ".") && net.ParseIP(host) == nil
	if config.usersFile() == "" || address.Scheme != "https" || !isDomain {
		return nil, nil
	}
	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: passkeyLife, TimeoutUVD: passkeyLife}
	return webauthn.New(&webauthn.Config{
		RPID: host, RPDisplayName: "Reveries", RPOrigins: []string{"https://" + address.Host},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
}

func (gallery *Gallery) passkeyHost() string {
	if gallery.passkeys == nil {
		return ""
	}
	return gallery.passkeys.Config.RPID
}

func (gallery *Gallery) passkeyRoutes() map[string]http.Handler {
	routes := map[string]http.Handler{}
	for path, handle := range map[string]func(http.ResponseWriter, *http.Request) error{
		"/auth/passkey":            gallery.startPasskeySignIn,
		"/auth/passkey/finish":     gallery.finishPasskeySignIn,
		"/auth/new-passkey":        gallery.startNewPasskey,
		"/auth/new-passkey/finish": gallery.finishNewPasskey,
	} {
		routes[path] = methods(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			setInviteHeaders(writer)
			if gallery.passkeys == nil {
				writeError(writer, http.StatusNotFound, "Passkeys need server.auth.usersFile and an https server.publicUrl")
				return
			}
			request.Body = http.MaxBytesReader(writer, request.Body, 1<<16)
			if err := handle(writer, request); err != nil {
				if errors.Is(err, errPasskeyExpired) {
					gallery.failedSignIn("Passkey refused: " + server.ErrorChain(err))
				} else {
					gallery.refusedSignIn(request, "Passkey refused: "+server.ErrorChain(err))
				}
				message := "This passkey does not work here. Try again, or sign in another way."
				if errors.Is(err, errPasskeyExpired) || errors.Is(err, errInviteUnavailable) {
					message = sentence(err.Error())
				}
				writeError(writer, http.StatusBadRequest, message)
			}
		}), http.MethodPost)
	}
	return routes
}

func (gallery *Gallery) startPasskeySignIn(writer http.ResponseWriter, _ *http.Request) error {
	options, session, err := gallery.passkeys.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return err
	}
	return gallery.askDevice(writer, options, pendingPasskey{Session: *session})
}

func (gallery *Gallery) finishPasskeySignIn(writer http.ResponseWriter, request *http.Request) error {
	pending, err := gallery.takePasskey(writer, request)
	if err != nil {
		return err
	}
	// read before the lock: a slow client must not hold up the others
	answer, err := protocol.ParseCredentialRequestResponse(request)
	if err != nil {
		return err
	}
	gallery.usersMutex.Lock()
	defer gallery.usersMutex.Unlock()
	user, _, err := gallery.passkeys.ValidatePasskeyLogin(func(_, username []byte) (webauthn.User, error) {
		users := gallery.access().users
		index := userIndex(users, string(username))
		if index < 0 {
			return nil, errors.New("the passkey belongs to no user")
		}
		return passkeyUser{users[index]}, nil
	}, pending.Session, answer)
	if err != nil {
		return err
	}
	gallery.startSession(writer, string(user.WebAuthnID()))
	writer.WriteHeader(http.StatusNoContent)
	return nil
}

func (gallery *Gallery) startNewPasskey(writer http.ResponseWriter, request *http.Request) error {
	if err := request.ParseForm(); err != nil {
		return err
	}
	current := gallery.access()
	pending := pendingPasskey{Invite: request.PostForm.Get("invite"), User: gallery.sessionUser(request)}
	if pending.Invite != "" {
		index := inviteIndex(current.invites, pending.Invite)
		if index < 0 || !current.invites[index].isActive(time.Now()) {
			return errInviteUnavailable
		}
		pending.User = current.invites[index].User
		if pending.User == "" {
			pending.User, pending.Name = newUsername(), strings.TrimSpace(request.PostForm.Get("name"))
		}
	}
	user := userConfig{Username: pending.User, Name: pending.Name}
	if index := userIndex(current.users, pending.User); index >= 0 {
		user = current.users[index]
	}
	if user.Username == "" || user.Share != "" {
		return errors.New("only a user or a person with an invite makes a passkey")
	}
	known := webauthn.Credentials(passkeyUser{user}.WebAuthnCredentials()).CredentialDescriptors()
	options, session, err := gallery.passkeys.BeginRegistration(passkeyUser{user}, webauthn.WithExclusions(known))
	if err != nil {
		return err
	}
	pending.Session = *session
	return gallery.askDevice(writer, options, pending)
}

func (gallery *Gallery) finishNewPasskey(writer http.ResponseWriter, request *http.Request) error {
	pending, err := gallery.takePasskey(writer, request)
	if err != nil {
		return err
	}
	credential, err := gallery.passkeys.FinishRegistration(
		passkeyUser{userConfig{Username: pending.User}}, pending.Session, request)
	if err != nil {
		return err
	}
	passkey := passkeyConfig{
		ID:  base64.RawURLEncoding.EncodeToString(credential.ID),
		Key: base64.RawURLEncoding.EncodeToString(credential.PublicKey), Synced: credential.Flags.BackupEligible,
	}
	add := func(user *userConfig) error {
		user.Passkeys = append(slices.Clone(user.Passkeys), passkey)
		if user.Name == "" {
			user.Name = pending.Name
		}
		return nil
	}
	if pending.Invite != "" {
		if err := gallery.redeemInvite(pending.Invite, pending.User, add); err != nil {
			return err
		}
		gallery.usersMutex.Lock()
		defer gallery.usersMutex.Unlock()
		users := gallery.access().users
		index := userIndex(users, pending.User)
		if index < 0 || !slices.Contains(users[index].Passkeys, passkey) {
			return errInviteUnavailable
		}
		gallery.startSession(writer, pending.User)
	} else if err := gallery.addPasskey(request, pending.User, add); err != nil {
		return err
	}
	writer.WriteHeader(http.StatusNoContent)
	return nil
}

func (gallery *Gallery) addPasskey(request *http.Request, username string, add func(*userConfig) error) error {
	return gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		index := userIndex(users, username)
		if index < 0 || gallery.sessionUser(request) != username {
			return nil, errors.New("the session ended")
		}
		return users, add(&users[index])
	})
}

func (gallery *Gallery) askDevice(writer http.ResponseWriter, options any, pending pendingPasskey) error {
	held, err := json.Marshal(pending)
	if err != nil {
		return err
	}
	signed := base64.RawURLEncoding.EncodeToString(append(gallery.sessions.sign(string(held)), held...))
	gallery.setCookie(writer, passkeyCookie, signed, int(passkeyLife/time.Second))
	writer.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(writer).Encode(options)
}

func (gallery *Gallery) takePasskey(writer http.ResponseWriter, request *http.Request) (pendingPasskey, error) {
	cookie, err := request.Cookie(passkeyCookie)
	if err != nil {
		return pendingPasskey{}, errPasskeyExpired
	}
	gallery.setCookie(writer, passkeyCookie, "", -1)
	held, valid := gallery.sessions.open(cookie.Value)
	var pending pendingPasskey
	if !valid || json.Unmarshal([]byte(held), &pending) != nil || time.Now().After(pending.Session.Expires) {
		return pendingPasskey{}, errPasskeyExpired
	}
	return pending, nil
}
