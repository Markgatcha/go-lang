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
