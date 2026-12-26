package cli

// AllCommands is the declarative contract of every cli command: the
// names it answers to, what it accepts, and its subcommands. The help
// page rendering belongs to yargs and is not reproduced here.
func AllCommands() []Command {
	return []Command{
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
					Name:     "print-port",
					Boolean:  true,
					Describe: "Print the configured listening port and exit",
				},
				{
					Name:     "prefix",
					Describe: "Server prefix for all routes and for browser app. E.g. \"/gallery\"",
				},
				{
					Name:     "user",
					Aliases:  []string{"U"},
					Array:    true,
					Describe: "User and password for basic authentication. Format is username:password. Password schema can be {SHA}, otherwise it is plain",
				},
				{
					Name:     "ip-whitelist-rule",
					Aliases:  []string{"rule", "R"},
					Array:    true,
					Describe: "IP whitelist rule in format type:network. E.g. allow:192.168.0/24 or deny:all. First matching rule wins.",
				},
				{
					Name:     "import-sources",
					Boolean:  true,
					Describe: "Import source files on start",
				},
				{
					Name:     "watch-sources",
					Boolean:  true,
					Describe: "Watch source files for changes",
				},
				{
					Name:     "api-server",
					String:   true,
					Describe: "Inference service URL",
				},
				{
					Name:     "api-server-timeout",
					Describe: "Inference service request timeout in seconds",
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
							Describe: "Accepted for HomeGallery compatibility",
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
