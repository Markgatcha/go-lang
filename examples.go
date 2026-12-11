package golang

import _ "embed"

// SignupExample is a streaming sign-up form in OpenUI Lang.
//
//go:embed examples/signup.lang
var SignupExample []byte

// DashboardExample is a dashboard in OpenUI Lang (tabs, table, bar chart).
//
//go:embed examples/dashboard.lang
var DashboardExample []byte

// ReposExample is the reactive searchable/sortable table pattern from the OpenUI docs.
//
//go:embed examples/repos.lang
var ReposExample []byte

// LiveExample queries a live JSON endpoint through a host tool.
//
//go:embed examples/live.lang
var LiveExample []byte

// LiveboardExample combines every built-in live tool in one program.
//
//go:embed examples/liveboard.lang
var LiveboardExample []byte

// GalleryExample renders every terminal-library component.
//
//go:embed examples/gallery.lang
var GalleryExample []byte
