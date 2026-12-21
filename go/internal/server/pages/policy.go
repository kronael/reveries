package pages

import (
	"html/template"
	"net/http"
)

var policy = template.Must(template.ParseFS(files, "base.html", "policy.html"))

func Policy(writer http.ResponseWriter, base string, privacy bool) error {
	return render(writer, http.StatusOK, policy, struct {
		AssetBase string
		Privacy   bool
	}{base, privacy})
}
