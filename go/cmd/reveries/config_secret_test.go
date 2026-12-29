package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAClientSecretComesFromItsFile(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"users.yml": rootUsers, "secret": "gsecret\n", "empty": "\n"})
	auth := func(google string) string {
		return "server:\n  publicUrl: https://h/\n  auth:\n    usersFile: " + filepath.Join(dir, "users.yml") +
			"\n    google: {clientId: gid, " + google + "}\n"
	}
	gallery := newGallery(t, auth("clientSecretFile: "+filepath.Join(dir, "secret")))
	if settings := gallery.config.Server.Auth.provider("google"); settings == nil || settings.ClientSecret != "gsecret" {
		t.Errorf("google = %+v", settings)
	}
	if err := gallery.config.validate(); err != nil {
		t.Errorf("a second check: %v", err)
	}
	for google, want := range map[string]string{
		"clientSecretFile: " + filepath.Join(dir, "gone"):                          "server.auth.google.clientSecretFile: open",
		"clientSecretFile: " + filepath.Join(dir, "empty"):                         "is empty",
		"clientSecret: gsecret, clientSecretFile: " + filepath.Join(dir, "secret"): "not both",
	} {
		_, err := loadGallery(newGalleryConfig(t, auth(google)))
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "gsecret") {
			t.Errorf("%s: %v, want %q", google, err, want)
		}
	}
}
