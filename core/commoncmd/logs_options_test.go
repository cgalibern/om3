package commoncmd

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parseLogsFlags(t *testing.T, args ...string) OptsLogs {
	t.Helper()
	var o OptsLogs
	flags := pflag.NewFlagSet("logs", pflag.ContinueOnError)
	FlagsLogs(flags, &o)
	require.NoError(t, flags.Parse(args))
	return o
}

// --since and --until take a systemd timestamp, one starting with "-"
// included. --lines is 50 by default, and the request carries no lines with a
// bound and no --lines, for the whole window to be read.
func TestLogsFlags(t *testing.T) {
	o := parseLogsFlags(t)
	assert.Equal(t, 50, o.Lines)
	assert.False(t, o.LinesSet)
	assert.Equal(t, 50, *o.LinesParam())
	assert.Nil(t, o.SinceParam())
	assert.Nil(t, o.UntilParam())

	o = parseLogsFlags(t, "--since", "-10min", "--until", "now")
	assert.Equal(t, "-10min", *o.SinceParam())
	assert.Equal(t, "now", *o.UntilParam())
	assert.Nil(t, o.LinesParam(), "the whole window")
	assert.Equal(t, 0, o.StreamConfig(nil).Lines, "the whole window, read locally")

	o = parseLogsFlags(t, "--since=yesterday", "--lines", "20")
	assert.True(t, o.LinesSet)
	assert.Equal(t, 20, *o.LinesParam(), "the last 20 of the window")
	assert.Equal(t, 20, o.StreamConfig(nil).Lines)

	o = parseLogsFlags(t, "--lines", "5")
	assert.Equal(t, 5, *o.LinesParam())

	c := parseLogsFlags(t, "--since", "-1h", "--until", "now").StreamConfig([]string{"OBJ_PATH=svc1"})
	assert.Equal(t, "-1h", c.Since)
	assert.Equal(t, "now", c.Until)
	assert.Equal(t, []string{"OBJ_PATH=svc1"}, c.Matches)
}

// --until is refused with --follow, which journalctl ignores it with.
func TestLogsFollowUntilIsRefused(t *testing.T) {
	assert.Error(t, parseLogsFlags(t, "--follow", "--until", "now").Validate())
	assert.NoError(t, parseLogsFlags(t, "--follow", "--since", "-1h").Validate())
	assert.NoError(t, parseLogsFlags(t, "--until", "now").Validate())
}

// The cluster logs command passes its log options whole: one copied field by
// field lost an option added later.
func TestClusterLogsPassesTheLogOptions(t *testing.T) {
	grep := "x"
	o := OptsLogs{Follow: true, Lines: 3, Filter: []string{"A=b"}, Grep: &grep, LinesSet: true, Since: "-1h", Until: "now"}
	cmd := (&CmdClusterLogs{OptsLogs: o}).asCommonCmd()
	assert.Equal(t, o, cmd.OptsLogs)
}
