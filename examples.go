package golang

import _ "embed"

// The embedded programs below back the CLI demos and the test suite.
// Runnable Example* functions demonstrating the public API (including
// ExampleSignupExample, which parses SignupExample) live in
// example_test.go.

// SignupExample is a streaming sign-up form in OpenUI Lang.
//
//go:embed examples/signup.lang
var SignupExample []byte

// DashboardExample is a dashboard in OpenUI Lang (tabs, table, bar chart).
//
//go:embed examples/dashboard.lang
var DashboardExample []byte

// SolarExample switches an hourly generation forecast between two weather conditions.
//
//go:embed examples/solar.lang
var SolarExample []byte

// LanderExample is a turn-based lunar landing game written in OpenUI Lang.
//
//go:embed examples/lander.lang
var LanderExample []byte

// CapacityExample models cost and demand with two bound sliders.
//
//go:embed examples/capacity.lang
var CapacityExample []byte

// TransitExample filters and sorts a sample departure board.
//
//go:embed examples/transit.lang
var TransitExample []byte

// NightlineExample is an overnight rail fare planner with live ticket totals.
//
//go:embed examples/nightline.lang
var NightlineExample []byte

// IncidentExample simulates restoring a service and sending a handoff.
//
//go:embed examples/incident.lang
var IncidentExample []byte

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

// ShowcaseExample is the design-forward demo: rounded bordered KPI
// cards, palette bar and braille line charts, a code block and a table.
//
//go:embed examples/showcase.lang
var ShowcaseExample []byte
