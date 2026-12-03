package daemonapi

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/opensvc/om3/v3/core/streamlog"
	"github.com/opensvc/om3/v3/daemon/api"
	"github.com/opensvc/om3/v3/daemon/rbac"
)

func TestReadableLogEntriesKeepTheNamespacesOfTheGrants(t *testing.T) {
	entries := []map[string]any{
		{"OBJ_PATH": "prod/svc/web"},
		{"OBJ_PATH": "dev/svc/web"},
		{"OBJ_PATH": "svc/dns"},
		// The configuration of the root namespace.
		{"OBJ_PATH": "/"},
		{"MESSAGE": "daemon: an entry of no object"},
	}
	cases := []struct {
		name   string
		grants rbac.Grants
		kept   []bool
	}{
		{"guest of prod", rbac.NewGrants("guest:prod"), []bool{true, false, false, false, false}},
		{"operator of root", rbac.NewGrants("operator:root"), []bool{false, false, true, true, false}},
		{"guest of all namespaces", rbac.NewGrants("guest"), []bool{true, true, true, true, false}},
		{"no grant", rbac.NewGrants(), []bool{false, false, false, false, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			readable := readableLogEntries(tc.grants)
			if readable == nil {
				t.Fatalf("expected the entries sorted out")
			}
			for i, m := range entries {
				if got := readable(m); got != tc.kept[i] {
					t.Errorf("%v: expected kept %v, got %v", m, tc.kept[i], got)
				}
			}
		})
	}
	if readableLogEntries(rbac.NewGrants("root")) != nil {
		t.Errorf("expected root to read every entry")
	}
}

func TestHasObjectAccess(t *testing.T) {
	if hasObjectAccess(rbac.NewGrants()) {
		t.Errorf("expected no access with no grant")
	}
	if !hasObjectAccess(rbac.NewGrants("guest:prod")) {
		t.Errorf("expected access with a namespace grant")
	}
	if !hasObjectAccess(rbac.NewGrants("operator")) {
		t.Errorf("expected access with a cluster-wide grant")
	}
}

// A log request reads the last 50 entries by default. With since or until,
// every entry of their window, or the last lines of it when given.
func TestLogStreamConfigLines(t *testing.T) {
	str := func(s string) *string { return &s }
	n := func(i int) *int { return &i }
	cases := []struct {
		name   string
		params api.GetNodeLogsParams
		lines  int
	}{
		{"default", api.GetNodeLogsParams{}, 50},
		{"lines", api.GetNodeLogsParams{Lines: n(10)}, 10},
		{"since, the whole window", api.GetNodeLogsParams{Since: str("-1h")}, 0},
		{"until, the whole window", api.GetNodeLogsParams{Until: str("now")}, 0},
		{"since and lines", api.GetNodeLogsParams{Since: str("-1h"), Lines: n(5)}, 5},
	}
	for _, c := range cases {
		got := logStreamConfig(c.params, nil)
		if got.Lines != c.lines {
			t.Errorf("%s: lines %d, want %d", c.name, got.Lines, c.lines)
		}
	}
	got := logStreamConfig(api.GetNodeLogsParams{Since: str("yesterday"), Until: str("-1h")}, nil)
	if got.Since != "yesterday" || got.Until != "-1h" {
		t.Errorf("since and until not passed on: %+v", got)
	}
}

// A read refused as it starts answers its reason: 400 for a time journalctl
// refuses or an until with follow, 501 for a grep journalctl lacks.
func TestLogStartErrorStatus(t *testing.T) {
	cases := []struct {
		err    error
		status int
	}{
		{fmt.Errorf("%w: Failed to parse timestamp: garbage", streamlog.ErrTimeSpec), http.StatusBadRequest},
		{streamlog.ErrFollowUntil, http.StatusBadRequest},
		{streamlog.ErrGrepUnsupported, http.StatusNotImplemented},
		{errors.New("exec: journalctl: not found"), http.StatusInternalServerError},
	}
	for _, c := range cases {
		if status, _ := logStartErrorStatus(c.err); status != c.status {
			t.Errorf("%s: status %d, want %d", c.err, status, c.status)
		}
	}
}
