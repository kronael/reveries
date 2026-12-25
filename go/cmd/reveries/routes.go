package main

import (
	"net/http"
	"net/url"

	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

func (gallery *Gallery) routes() http.Handler {
	apiServerURL, apiServerTimeout := gallery.config.apiServer()
	protected := http.NewServeMux()
	protected.Handle("/text-embed", methods(server.TextEmbedHandler(
		apiServerURL, apiServerTimeout, gallery.errorf,
	), http.MethodPost))
	protected.Handle("/text-embed/", http.HandlerFunc(handleUnknownAPI))
	protected.Handle("/api/search.json", methods(
		http.HandlerFunc(gallery.handleSearch), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/suggest.json", methods(
		http.HandlerFunc(gallery.handleSuggest), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/entry/{id}", methods(
		http.HandlerFunc(gallery.handleEntry), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/database.json", methods(
		http.HandlerFunc(gallery.handleDatabase), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/events.json", methods(
		http.HandlerFunc(gallery.handleEvents), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/people/merge", methods(gallery.signedIn(http.HandlerFunc(gallery.handlePersonMerge)), http.MethodPost))
	protected.Handle("/api/events", methods(
		http.HandlerFunc(gallery.handlePushEvent), http.MethodPost,
	))
	protected.Handle("/api/events/stream", methods(
		http.HandlerFunc(gallery.handleEventStream), http.MethodGet,
	))
	protected.Handle("/api/sources", methods(
		http.HandlerFunc(gallery.handleSources), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/sources/", methods(
		http.HandlerFunc(gallery.handleSources), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/plugins.json", methods(
		http.HandlerFunc(gallery.handlePlugins), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/zip", methods(
		http.HandlerFunc(gallery.handleZip), http.MethodPost,
	))
	protected.Handle("/api/move", methods(
		http.HandlerFunc(gallery.handleMove), http.MethodGet, http.MethodPost,
	))
	protected.Handle("/mcp", methods(gallery.mcpHandler(protected), http.MethodPost))
	protected.Handle("/mcp/", http.HandlerFunc(handleUnknownAPI))
	if gallery.debugToken != "" {
		protected.Handle("/api/debug/console", methods(
			http.HandlerFunc(gallery.handleDebugConsole), http.MethodPost,
		))
	}
	protected.Handle("/api", http.HandlerFunc(handleUnknownAPI))
	protected.Handle("/api/", http.HandlerFunc(handleUnknownAPI))
	protected.Handle("/files", methods(
		http.HandlerFunc(gallery.handleFiles), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/files/", methods(
		http.HandlerFunc(gallery.handleFiles), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/view/files", methods(
		http.HandlerFunc(gallery.handleFiles), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/view/files/", methods(
		http.HandlerFunc(gallery.handleFiles), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/plugins", methods(
		http.HandlerFunc(handleUnknownPluginAsset), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/plugins/", methods(
		http.HandlerFunc(handleUnknownPluginAsset), http.MethodGet, http.MethodHead,
	))
	for pattern, handler := range gallery.adminRoutes() {
		protected.Handle(pattern, gallery.admin(handler))
	}
	for pattern, handler := range gallery.photoLinkRoutes() {
		protected.Handle(pattern, gallery.signedIn(handler))
	}
	for pattern, handler := range gallery.accountRoutes() {
		protected.Handle(pattern, gallery.signedIn(handler))
	}
	protected.Handle("/auth/logout", methods(
		http.HandlerFunc(gallery.handleLogout), http.MethodPost,
	))
	protected.Handle("/", methods(
		http.HandlerFunc(gallery.handleWebapp), http.MethodGet, http.MethodHead,
	))

	outer := http.NewServeMux()
	outer.Handle("/about", methods(http.HandlerFunc(gallery.handleAbout), http.MethodGet, http.MethodHead))
	for _, path := range []string{"/privacy", "/terms"} {
		outer.Handle(path, methods(http.HandlerFunc(gallery.handlePolicy), http.MethodGet, http.MethodHead))
	}
	outer.Handle("/health", methods(
		http.HandlerFunc(gallery.handleHealth), http.MethodGet, http.MethodHead,
	))
	outer.Handle("/ready", methods(
		http.HandlerFunc(gallery.handleReady), http.MethodGet, http.MethodHead,
	))
	outer.Handle("GET /auth/share/{token}", http.HandlerFunc(gallery.handleShareSignIn))
	for pattern, up := range map[string]string{"GET /share/{id}": "../", "GET /share/{id}/{$}": "../../"} {
		outer.Handle(pattern, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			redirect(writer, up+"view/"+url.PathEscape(request.PathValue("id")))
		}))
	}
	outer.Handle("GET /s/{name}", http.HandlerFunc(gallery.handlePhotoLink))
	outer.Handle("GET /s/{name}/photo", gallery.handlePhotoLinkFile(sharedPhoto))
	outer.Handle("GET /s/{name}/video", gallery.handlePhotoLinkFile(sharedVideo))
	outer.Handle("GET /join/{token}", http.HandlerFunc(gallery.handleJoin))
	for pattern, handler := range gallery.oauthRoutes() {
		outer.Handle(pattern, handler)
	}
	outer.Handle("GET /auth/passkey.js", http.HandlerFunc(pages.PasskeyScript))
	crossOrigin := http.NewCrossOriginProtection()
	// validated at load
	origin, _ := server.PublicOrigin(gallery.config.Server.PublicURL)
	if origin != "" {
		// well formed by PublicOrigin
		_ = crossOrigin.AddTrustedOrigin(origin)
	}
	outer.Handle("/auth/sign-in", crossOrigin.Handler(methods(
		http.HandlerFunc(gallery.handleSignIn), http.MethodGet, http.MethodHead, http.MethodPost,
	)))
	for pattern, handler := range gallery.passkeyRoutes() {
		outer.Handle(pattern, crossOrigin.Handler(handler))
	}
	application := gallery.staticAssets(
		gallery.gate(crossOrigin.Handler(protected)),
	)
	outer.Handle("/", server.Compression(application))
	prefix := server.RouterPrefix(gallery.config.Server.Prefix)
	return server.SecurityHeaders(gallery.errorPages(rejectUnsafePath(mountPrefix(prefix, outer))))
}
