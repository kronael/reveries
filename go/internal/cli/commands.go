package cli

// AllCommands is the declarative contract of every cli command: the
// names it answers to, what it accepts, and its subcommands. The help
// page rendering belongs to yargs and is not reproduced here.
func AllCommands() []Command {
	return []Command{
		{
			Names:    []string{"index"},
			Describe: "File index",
			Subcommands: []Command{
				{
					Names:    []string{"$0", "create", "update"},
					Describe: "Create or update file index",
					Options: []Option{
						{
							Name:     "index",
							Aliases:  []string{"i"},
							Default:  "index.idx",
							Describe: "File index filename",
						},
						{
							Name:      "directory",
							Aliases:   []string{"d", "dir"},
							AliasList: true,
							Default:   ".",
							Describe:  "Directory of file index",
						},
						{
							Name:     "checksum",
							Aliases:  []string{"C"},
							Boolean:  true,
							Default:  true,
							Describe: "Create file checksums",
						},
						{
							Name:     "exclude",
							Aliases:  []string{"e"},
							Array:    true,
							Describe: "Exclude gitignore pattern",
						},
						{
							Name:     "exclude-from-file",
							Aliases:  []string{"E"},
							Describe: "Exclude gitignore patterns from file",
						},
						{
							Name:     "dry-run",
							Aliases:  []string{"n"},
							Describe: "Do not perform any writes",
						},
						{
							Name:     "exclude-if-present",
							Aliases:  []string{"X"},
							Describe: "Exclude files and directories if file is present",
						},
						{
							Name:     "matcher",
							Aliases:  []string{"m"},
							Default:  "size-ctime-inode",
							Describe: "File matcher for index merge by: size, size-ctime, size-ctime-inode",
						},
						{
							Name:     "max-filesize",
							String:   true,
							Describe: "Limit files up to given filesize. Example values are 2096, 5M or 0.2G. See also option --keep-known",
						},
						{
							Name:     "keep-known",
							Boolean:  true,
							Default:  true,
							Describe: "Keep known files if option --max-filesize is used, even if they have larger size. If set to false, remove larger files from index",
						},
						{
							Name:     "add-limits",
							String:   true,
							Describe: "Limits of new index files for incremental imports. Format is initial,add?,factor?,max?. Eg. 200,500,1.25,8000",
						},
						{
							Name:     "journal",
							Aliases:  []string{"j"},
							String:   true,
							Describe: "Create index journal with given id",
						},
					},
				},
				{
					Names:    []string{"journal"},
					Describe: "Journal operations",
					Options: []Option{
						{
							Name:     "index",
							Aliases:  []string{"i"},
							Default:  "index.idx",
							Describe: "File index filename",
						},
						{
							Name:     "journal",
							Aliases:  []string{"j"},
							Describe: "Journal identifier",
						},
						{
							Name:     "remove",
							Aliases:  []string{"r"},
							Boolean:  true,
							Describe: "Removes the journal",
						},
						{
							Name:     "dry-run",
							Aliases:  []string{"n"},
							Describe: "Do not perform any writes",
						},
					},
					Subcommands: []Command{
						{
							Names:    []string{"apply"},
							Describe: "Apply file index journal to file index",
							Options: []Option{
								{
									Name:     "keep",
									Aliases:  []string{"keep-journal"},
									Boolean:  true,
									Describe: "Do not remove journal file",
								},
							},
						},
						{
							Names:    []string{"remove"},
							Describe: "Remove file index journal",
						},
					},
				},
				{
					Names:    []string{"stats"},
					Describe: "Print index statistics",
					Options: []Option{
						{
							Name:     "index",
							Aliases:  []string{"i"},
							Default:  "index.idx",
							Describe: "File index filename",
						},
					},
				},
			},
		},
		{
			Names:    []string{"extract"},
			Describe: "Extract meta data and calculate preview files",
			Options: []Option{
				{
					Name:     "index",
					Aliases:  []string{"i"},
					Array:    true,
					Describe: "File index",
				},
				{
					Name:     "storage",
					Aliases:  []string{"s"},
					Describe: "Storage directory",
				},
				{
					Name:     "exclude",
					Aliases:  []string{"e"},
					Array:    true,
					Describe: "Exclude gitignore pattern",
				},
				{
					Name:     "exclude-from-file",
					Aliases:  []string{"E"},
					Describe: "Exclude gitignore patterns from file",
				},
				{
					Name:     "checksum-from",
					Aliases:  []string{"C"},
					Describe: "Only entries with newer sha1 checksum date in ISO 8601 format",
				},
				{
					Name:     "api-server",
					Describe: "API server url for image similarity, face and object detection",
				},
				{
					Name:     "api-server-timeout",
					Describe: "Timeout for api server calls in seconds",
				},
				{
					Name:     "api-server-concurrent",
					Describe: "Concurrent calls to api server",
				},
				{
					Name:     "concurrent",
					Describe: "Count of concurrent entry processing. 0 for auto. Set it to 1 on extrator issues",
				},
				{
					Name:     "skip",
					Describe: "Skip given entries before processing",
				},
				{
					Name:     "limit",
					Describe: "Limit amount of entry processing. 0 for no limit",
				},
				{
					Name:     "print-entry",
					Boolean:  true,
					Describe: "Logs every entry for debugging purposes",
				},
				{
					Name:     "geo-server",
					Describe: "Geo address server url",
				},
				{
					Name:     "geo-address-language",
					Array:    true,
					Describe: "Preferred address languages for geo code reverse lookups",
				},
				{
					Name:     "journal",
					String:   true,
					Describe: "File index journal suffix",
				},
				{
					Name:     "use-native",
					String:   true,
					Array:    true,
					Describe: "Use native system executables. Possible values are exitool, vipsthumbnail, convert, ffprobe or ffmpeg",
				},
				{
					Name:     "config",
					Aliases:  []string{"c"},
					Describe: "Configuration file",
				},
				{
					Name:     "auto-config",
					Boolean:  true,
					Default:  true,
					Describe: "Search for configuration on common configuration directories",
				},
			},
		},
		{
			Names:    []string{"database"},
			Describe: "Database commands",
			Options: []Option{
				{
					Name:     "config",
					Aliases:  []string{"c"},
					Describe: "Configuration file",
				},
				{
					Name:     "auto-config",
					Boolean:  true,
					Default:  true,
					Describe: "Search for configuration on common configuration directories",
				},
				{
					Name:     "database",
					Aliases:  []string{"d"},
					Describe: "Database filename",
				},
			},
			Subcommands: []Command{
				{
					Names:    []string{"create", "$0"},
					Describe: "Create database from file indices, extracted meta data and preview files from the storage",
					Options: []Option{
						{
							Name:     "index",
							Aliases:  []string{"i"},
							Array:    true,
							Describe: "File index",
						},
						{
							Name:     "storage",
							Aliases:  []string{"s"},
							Describe: "Storage directory",
						},
						{
							Name:     "exclude",
							Aliases:  []string{"e"},
							Array:    true,
							Describe: "Exclude gitignore pattern",
						},
						{
							Name:     "exclude-from-file",
							Aliases:  []string{"E"},
							Describe: "Exclude gitignore patterns from file",
						},
						{
							Name:     "journal",
							String:   true,
							Describe: "Journal id",
						},
					},
				},
				{
					Names:    []string{"remove"},
					Describe: "Remove entries by given query",
					Options: []Option{
						{
							Name:     "events",
							Aliases:  []string{"e"},
							Describe: "Events filename",
						},
						{
							Name:     "query",
							Aliases:  []string{"q"},
							String:   true,
							Describe: "Query to remove from the database",
						},
						{
							Name:      "keep",
							Aliases:   []string{"k", "inverse"},
							AliasList: true,
							Boolean:   true,
							Describe:  "Keep matching entries instead of removing it",
						},
						{
							Name:     "dry-run",
							Aliases:  []string{"n"},
							Describe: "Do not perform any writes",
						},
						{
							Name:     "config",
							Aliases:  []string{"c"},
							Describe: "Configuration file",
						},
					},
				},
			},
		},
		{
			Names:    []string{"server"},
			Describe: "Start web server",
			Options: []Option{
				{
					Name:     "config",
					Aliases:  []string{"c"},
					Describe: "Configuration files",
				},
				{
					Name:     "auto-config",
					Boolean:  true,
					Default:  true,
					Describe: "Search for configuration on common configuration directories",
				},
				{
					Name:     "storage",
					Aliases:  []string{"s"},
					Describe: "Storage directory",
				},
				{
					Name:     "database",
					Aliases:  []string{"d"},
					Describe: "Database filename",
				},
				{
					Name:     "events",
					Aliases:  []string{"e"},
					Describe: "Events filename",
				},
				{
					Name:     "host",
					Aliases:  []string{"H"},
					String:   true,
					Describe: "Listening host IP address",
				},
				{
					Name:     "port",
					Aliases:  []string{"p"},
					Describe: "Listening TCP port",
				},
				{
					Name:     "key",
					Aliases:  []string{"K"},
					Describe: "SSL key file",
				},
				{
					Name:     "cert",
					Aliases:  []string{"C"},
					Describe: "SSL certificate file",
				},
				{
					Name:     "prefix",
					Describe: "Server prefix for all routes and for browser app. E.g. \"/gallery\"",
				},
				{
					Name:     "base-path",
					Aliases:  []string{"b"},
					Describe: "Base path of browser app only. E.g. \"/gallery\". See also prefix option",
				},
				{
					Name:     "user",
					Aliases:  []string{"U"},
					Array:    true,
					Describe: "User and password for basic authentication. Format is username:password. Password schema can be {SHA}, otherwise it is plain",
				},
				{
					Name:      "ip-whitelist-rule",
					Aliases:   []string{"rule", "R"},
					AliasList: true,
					Array:     true,
					Describe:  "IP whitelist rule in format type:network. E.g. allow:192.168.0/24 or deny:all. First matching rule wins.",
				},
				{
					Name:     "open-browser",
					Boolean:  true,
					Describe: "Open browser on server start",
				},
				{
					Name:     "remote-console-token",
					String:   true,
					Describe: "Enable remote console with given debug auth token",
				},
				{
					Name:     "import-sources",
					Boolean:  true,
					Default:  true,
					Describe: "Import source files on start",
				},
				{
					Name:     "watch-sources",
					Boolean:  true,
					Default:  true,
					Describe: "Watch source files for changes",
				},
				{
					Name:     "api-server",
					String:   true,
					Describe: "ML API server URL",
				},
				{
					Name:     "api-server-timeout",
					Describe: "ML API request timeout in seconds",
				},
			},
		},
		{
			Names:    []string{"storage"},
			Describe: "Storage utils",
			Options: []Option{
				{
					Name:     "config",
					Aliases:  []string{"c"},
					Describe: "Configuration file",
				},
				{
					Name:     "auto-config",
					Boolean:  true,
					Default:  true,
					Describe: "Search for configuration on common configuration directories",
				},
				{
					Name:     "storage",
					Aliases:  []string{"s"},
					Describe: "Storage directory",
				},
			},
			Subcommands: []Command{
				{
					Names:    []string{"purge"},
					Describe: "Purge orphean storage files",
					Options: []Option{
						{
							Name:     "database",
							Aliases:  []string{"d"},
							Describe: "Database file",
						},
						{
							Name:     "index",
							Aliases:  []string{"i"},
							Array:    true,
							Describe: "Optional index file",
						},
						{
							Name:     "dry-run",
							Aliases:  []string{"n"},
							Boolean:  true,
							Describe: "Do not perform any writes",
						},
					},
				},
			},
		},
		{
			Names:    []string{"export"},
			Describe: "Export commands",
			Options: []Option{
				{
					Name:     "config",
					Aliases:  []string{"c"},
					Describe: "Configuration file",
				},
				{
					Name:     "auto-config",
					Boolean:  true,
					Default:  true,
					Describe: "Search for configuration on common configuration directories",
				},
				{
					Name:     "database",
					Aliases:  []string{"d"},
					Describe: "Database filename",
				},
				{
					Name:     "events",
					Aliases:  []string{"e"},
					Describe: "Events filename",
				},
			},
			Subcommands: []Command{
				{
					Names:    []string{"static", "$0"},
					Describe: "Create a static website export",
					Options: []Option{
						{
							Name:     "storage",
							Aliases:  []string{"s"},
							Describe: "Storage directory",
						},
						{
							Name:     "output",
							Aliases:  []string{"o"},
							Describe: "Output directory of export",
						},
						{
							Name:     "file",
							Aliases:  []string{"f"},
							Describe: "Archive filename of export. Must end with .zip or .tar.gz",
						},
						{
							Name:     "keep",
							Aliases:  []string{"k"},
							Describe: "Keep outputdirectory on archives",
						},
						{
							Name:     "query",
							Aliases:  []string{"q"},
							Describe: "Search query for matching entries",
						},
						{
							Name:      "base-path",
							Aliases:   []string{"b", "prefix"},
							AliasList: true,
							Default:   "/",
							Describe:  "Base path of static page. e.g. \"/gallery\"",
						},
						{
							Name:     "edit",
							Default:  false,
							Describe: "Enable edit menu",
						},
					},
				},
				{
					Names:    []string{"meta"},
					Describe: "Export meta data to xmp sidecar files",
					Options: []Option{
						{
							Name:     "index",
							Aliases:  []string{"i"},
							Array:    true,
							Describe: "Index file",
						},
						{
							Name:     "changes-after",
							Aliases:  []string{"A"},
							String:   true,
							Describe: "Only write meta data changes after given date (in ISO 8601)",
						},
						{
							Name:     "dry-run",
							Aliases:  []string{"n"},
							Boolean:  true,
							Default:  false,
							Describe: "Do not perform any writes",
						},
					},
				},
			},
		},
		{
			Names:    []string{"fetch"},
			Describe: "Fetch and merge from remote",
			Options: []Option{
				{
					Name:      "server-url",
					Aliases:   []string{"u", "url"},
					AliasList: true,
					Describe:  "Gallery server url",
				},
				{
					Name:     "insecure",
					Aliases:  []string{"k"},
					Boolean:  true,
					Describe: "Do not verify HTTPS certificates",
				},
				{
					Name:     "query",
					Aliases:  []string{"q"},
					String:   true,
					Describe: "Search query",
				},
				{
					Name:     "database",
					Aliases:  []string{"d"},
					Describe: "Database filename",
				},
				{
					Name:     "events",
					Aliases:  []string{"e"},
					Describe: "Events filename",
				},
				{
					Name:     "storage",
					Aliases:  []string{"s"},
					Describe: "Storage directory",
				},
				{
					Name:     "delete",
					Aliases:  []string{"D"},
					Boolean:  true,
					Default:  false,
					Describe: "Delete local files which are missing remote for all remote index",
				},
				{
					Name:     "watch",
					Aliases:  []string{"w"},
					Boolean:  true,
					Default:  false,
					Describe: "Watch server for database change and fetch remote on changes",
				},
				{
					Name:     "force-download",
					Boolean:  true,
					Default:  false,
					Describe: "Force to download and overwrite preview files. Use this option if the remote preview content changed (e.g. through a fix)",
				},
				{
					Name:     "download-all",
					Boolean:  true,
					Default:  false,
					Describe: "Download preview files from all remote entries. Use this option if preview files are missing from remote",
				},
				{
					Name:     "config",
					Aliases:  []string{"c"},
					Describe: "Configuration file",
				},
				{
					Name:     "auto-config",
					Boolean:  true,
					Default:  true,
					Describe: "Search for configuration on common configuration directories",
				},
			},
		},
		{
			Names:    []string{"cast"},
			Describe: "Cast media slideshow to Google Chromecast",
			Options: []Option{
				{
					Name:      "server-url",
					Aliases:   []string{"u", "url"},
					AliasList: true,
					Describe:  "Gallery server url",
				},
				{
					Name:     "query",
					Aliases:  []string{"q"},
					String:   true,
					Describe: "Search query",
				},
				{
					Name:     "proxy",
					Boolean:  true,
					Default:  true,
					Describe: "Use HTTP proxy. Chromecast does not support internal DNS and self-signed certificates. The proxy bypasses this limit. Use --no-proxy to disable it for public galleries",
				},
				{
					Name:     "proxy-ip",
					Describe: "Use given IP for proxy. Auto detect if not given",
				},
				{
					Name:     "port",
					Aliases:  []string{"p"},
					Default:  float64(38891),
					Describe: "Proxy port",
				},
				{
					Name:     "insecure",
					Aliases:  []string{"k"},
					Boolean:  true,
					Describe: "Do not verify HTTPS certificates. Disable it by --no-insecure if you know what you do",
				},
				{
					Name:      "random",
					Aliases:   []string{"shuffle", "s"},
					AliasList: true,
					Boolean:   true,
					Describe:  "Randomize playback. Use --no-random for linear order",
				},
				{
					Name:      "reverse",
					Aliases:   []string{"r"},
					AliasList: true,
					Boolean:   true,
					Describe:  "Reverse order. Default order is by date oldest first",
				},
				{
					Name:     "delay",
					Default:  float64(5),
					Describe: "Delay between the images in seconds",
				},
				{
					Name:     "max-preview-size",
					Default:  float64(1920),
					Describe: "Maximum size of preview images",
				},
			},
		},
		{
			Names:    []string{"interactive", "$0"},
			Describe: "Interactive menu",
			Options: []Option{
				{
					Name:     "config",
					Aliases:  []string{"c"},
					Describe: "Configuration file",
				},
			},
		},
		{
			Names:    []string{"run"},
			Describe: "Run common tasks",
			Options: []Option{
				{
					Name:     "config",
					Aliases:  []string{"c"},
					Describe: "Configuration file",
				},
				{
					Name:     "auto-config",
					Boolean:  true,
					Default:  true,
					Describe: "Search for configuration on common configuration directories",
				},
			},
			Subcommands: []Command{
				{
					Names:    []string{"init"},
					Describe: "Initialize the gallery configuration",
					Options: []Option{
						{
							Name:    "source",
							Aliases: []string{"s"},
							Array:   true,
						},
						{
							Name:    "force",
							Aliases: []string{"f"},
							Boolean: true,
						},
					},
				},
				{
					Names:    []string{"server"},
					Describe: "Start the webserver",
				},
				{
					Names:    []string{"import"},
					Describe: "Import and update new files from sources",
					Options: []Option{
						{
							Name:     "initial",
							Aliases:  []string{"i"},
							Boolean:  true,
							Describe: "Run initial incremental import",
						},
						{
							Name:     "update",
							Aliases:  []string{"u"},
							Boolean:  true,
							Describe: "Check and import new files",
						},
						{
							Name:     "small-files",
							Aliases:  []string{"s"},
							Boolean:  true,
							Describe: "Import only small files up to 20MB to exclude big files such as videos to speed up the initial import",
						},
						{
							Name:     "watch",
							Aliases:  []string{"w"},
							Boolean:  true,
							Describe: "Watch files for changes and run import on changes",
						},
						{
							Name:     "watch-delay",
							Default:  float64(10),
							Describe: "Delay import after file change detection in seconds. A new file change refreshes the previous delay",
						},
						{
							Name:     "watch-max-delay",
							Default:  float64(600),
							Describe: "Maximum delay after file change detection in seconds. Set it to 0 for immediate import on file change",
						},
						{
							Name:     "watch-poll-interval",
							Default:  float64(0),
							Describe: "Use poll interval in seconds. If set 0 watch mode uses fs events if available.",
						},
						{
							Name:     "import-on-start",
							Boolean:  true,
							Default:  true,
							Describe: "Run import on watch start",
						},
					},
				},
			},
		},
		{
			Names:    []string{"plugin"},
			Describe: "Plugin handling",
			Options: []Option{
				{
					Name:     "config",
					Aliases:  []string{"c"},
					Describe: "Configuration file",
				},
				{
					Name:     "auto-config",
					Boolean:  true,
					Default:  true,
					Describe: "Search for configuration on common configuration directories",
				},
			},
			Subcommands: []Command{
				{
					Names:    []string{"create"},
					Describe: "Create a new plugin",
					Options: []Option{
						{
							Name:     "name",
							Aliases:  []string{"n"},
							Describe: "Plugin name",
						},
						{
							Name:     "dir",
							Aliases:  []string{"d"},
							Describe: "Base directory of plugins. The plugin will be created as separate directory of given plugin name below",
						},
						{
							Name:     "sourceType",
							Aliases:  []string{"t"},
							Default:  "vanilla",
							Describe: "Source language type",
						},
						{
							Name:     "environment",
							Aliases:  []string{"e"},
							Array:    true,
							Default:  "server",
							Describe: "Plugin environments",
						},
						{
							Name:     "modules",
							Aliases:  []string{"m"},
							Array:    true,
							Describe: "Plugin modules. Any set of extractor, database",
						},
						{
							Name:     "force",
							Aliases:  []string{"f"},
							Boolean:  true,
							Default:  false,
							Describe: "Force plugin folder overwrite if exists",
						},
					},
				},
				{
					Names:    []string{"list", "ls", "$0"},
					Describe: "List plugins",
					Subcommands: []Command{
						{
							Names:    []string{"plugins", "$0"},
							Describe: "List plugins",
							Options: []Option{
								{
									Name:     "long",
									Boolean:  true,
									Default:  false,
									Describe: "Long version",
								},
								{
									Name:     "json",
									Boolean:  true,
									Default:  false,
									Describe: "Print plugins in JSON format",
								},
							},
						},
					},
				},
			},
		},
	}
}
