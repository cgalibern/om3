package streamlog

import (
	"errors"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubCheckTimeArgs replaces the journalctl check of the time arguments for
// the test, recording the arguments it is given.
func stubCheckTimeArgs(t *testing.T, err error) *[]string {
	t.Helper()
	saved := checkTimeArgs
	var got []string
	checkTimeArgs = func(timeArgs []string) error {
		got = append([]string{}, timeArgs...)
		return err
	}
	t.Cleanup(func() { checkTimeArgs = saved })
	return &got
}

// A read with no bound is the last Lines entries, as before. A bounded read
// gives journalctl the bounds in the = form, a value starting with "-" not to
// be read as an option, and no -n: the last Lines of the window are kept by
// the tail.
func TestReadOptions(t *testing.T) {
	assert.Equal(t, []string{"-n", "50"}, StreamConfig{Lines: 50}.readOptions())
	assert.Equal(t, []string{"--since=-1h"}, StreamConfig{Lines: 50, Since: "-1h"}.readOptions())
	assert.Equal(t, []string{"--until=now"}, StreamConfig{Until: "now"}.readOptions())
	assert.Equal(t, []string{"--since=yesterday", "--until=2026-12-02 10:00:00"},
		StreamConfig{Since: "yesterday", Until: "2026-12-02 10:00:00"}.readOptions())

	assert.Equal(t, 0, StreamConfig{Lines: 50}.tail(), "no bound: journalctl -n reads the last ones")
	assert.Equal(t, 0, StreamConfig{Since: "-1h"}.tail(), "the whole window")
	assert.Equal(t, 20, StreamConfig{Since: "-1h", Lines: 20}.tail(), "the last 20 of the window")
}

// Until is refused with follow, which journalctl ignores: it would follow
// past it. Nothing is run.
func TestFollowUntilIsRefused(t *testing.T) {
	got := stubCheckTimeArgs(t, nil)
	err := StreamConfig{Follow: true, Until: "now"}.validate()
	require.ErrorIs(t, err, ErrFollowUntil)
	assert.Nil(t, *got, "journalctl not run")

	require.NoError(t, StreamConfig{Follow: true, Since: "-1h"}.validate(), "since is not")
}

// A since or an until journalctl refuses fails the read before it starts,
// with the message of journalctl. A read with no bound runs no check.
func TestATimeJournalctlRefusesFailsTheRead(t *testing.T) {
	got := stubCheckTimeArgs(t, errors.New("invalid time: Failed to parse timestamp: garbage"))
	err := StreamConfig{Since: "garbage"}.validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Failed to parse timestamp")
	assert.Equal(t, []string{"--since=garbage"}, *got)

	*got = nil
	require.NoError(t, StreamConfig{Lines: 50}.validate())
	assert.Nil(t, *got, "no bound, no check")
}

// The journalctl check maps a refusal to ErrTimeSpec with its message, and
// takes what journalctl takes. Skipped where journalctl is absent.
func TestCheckTimeArgsWithJournalctl(t *testing.T) {
	if _, err := exec.LookPath("journalctl"); err != nil {
		t.Skip("no journalctl")
	}
	err := checkTimeArgs([]string{"--since=garbage"})
	require.ErrorIs(t, err, ErrTimeSpec)
	assert.Contains(t, err.Error(), "garbage")

	require.NoError(t, checkTimeArgs([]string{"--since=-1h", "--until=now"}))
	require.ErrorIs(t, checkTimeArgs([]string{"--since=now", "--until=-1h"}), ErrTimeSpec, "since after until")
}

// The tail keeps the last n entries read, in order.
func TestRingKeepsTheLastEntries(t *testing.T) {
	r := &ring{n: 3}
	for _, s := range []string{"a", "b", "c", "d", "e"} {
		r.add(Event{B: []byte(s)})
	}
	var got []string
	for _, e := range r.events {
		got = append(got, string(e.B))
	}
	assert.Equal(t, []string{"c", "d", "e"}, got)
	assert.Nil(t, StreamConfig{Since: "-1h"}.newTail(), "the whole window is sent as read")
	assert.NotNil(t, StreamConfig{Since: "-1h", Lines: 2}.newTail())
}
