// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package packageregistrytools

import (
	"testing"

	"github.com/eshu-hq/eshu-mcp/internal/routecontract"
)

// TestManifestDependenciesIncludeDevThreeState pins the eshu-hq/eshu#12259
// include_dev_dependencies encoding: forwarded only when the caller set a
// boolean, so the handler's false default applies otherwise.
func TestManifestDependenciesIncludeDevThreeState(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		value   any
		set     bool
		want    string
		present bool
	}{
		{name: "absent"},
		{name: "null", value: nil, set: true},
		{name: "true", value: true, set: true, want: "true", present: true},
		{name: "false", value: false, set: true, want: "false", present: true},
		{name: "string_dropped", value: "true", set: true},
	} {
		args := routecontract.Arguments{"repository_id": "repository:r_1"}
		if tc.set {
			args["include_dev_dependencies"] = tc.value
		}
		req, handled := Route("list_repository_manifest_dependencies", args)
		if !handled {
			t.Fatalf("%s: not handled", tc.name)
		}
		got, ok := req.Query["include_dev_dependencies"]
		if ok != tc.present || got != tc.want {
			t.Errorf("%s: include_dev_dependencies = %q (present=%v), want %q (present=%v)", tc.name, got, ok, tc.want, tc.present)
		}
		if req.Query["repository_id"] != "repository:r_1" || req.Query["limit"] != "50" {
			t.Errorf("%s: query = %#v, want repository_id and default limit", tc.name, req.Query)
		}
	}
}
