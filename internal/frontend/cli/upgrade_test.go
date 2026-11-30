package cli

import (
	"errors"
	"testing"

	"reasonix/internal/platform/endpoint"
)

func TestUpgradeRefusesWithoutContactingAnyServer(t *testing.T) {
	for _, args := range [][]string{nil, {"--check"}, {"--force"}, {"stable"}, {"preview", "--force"}, {"--channel", "stable"}} {
		if _, err := upgradeRefusal(args); !errors.Is(err, endpoint.ErrUnavailable) {
			t.Errorf("upgrade %q = %v, want endpoint.ErrUnavailable", args, err)
		}
	}
	help, err := upgradeRefusal([]string{"--help"})
	if err != nil || help == "" {
		t.Errorf("upgrade --help = (%q, %v), want the usage and no refusal", help, err)
	}
}

func TestUpgradeCommandExitCodes(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want int
	}{
		{nil, 1},
		{[]string{"--channel", "rc"}, 2},
		{[]string{"--help"}, 0},
	} {
		if got := upgradeCommand(tc.args); got != tc.want {
			t.Errorf("upgradeCommand(%q) = %d, want %d", tc.args, got, tc.want)
		}
	}
}

func TestCLIReleaseChannelContract(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  cliReleaseChannel
		ok    bool
	}{
		{"", cliReleaseStable, true},
		{"stable", cliReleaseStable, true},
		{"PREVIEW", cliReleaseStable, true},
		{"canary", cliReleaseStable, true},
		{"next", cliReleaseStable, true},
		{"rc", "", false},
	} {
		got, err := parseCLIReleaseChannel(tc.value)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("parseCLIReleaseChannel(%q) = (%q, %v), want (%q, ok=%v)", tc.value, got, err, tc.want, tc.ok)
		}
	}
}

func TestParseCLIUpgradeSyntaxAcceptsLegacyForms(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"preview"},
		{"--check", "stable"},
		{"preview", "--force"},
		{"--channel", "preview"},
		{"preview", "--channel=stable"},
	} {
		if _, err := parseCLIUpgradeSyntax(args); err != nil {
			t.Errorf("parseCLIUpgradeSyntax(%q) = %v, want accepted", args, err)
		}
	}
}

func TestParseCLIUpgradeChannelRejectsAmbiguousArguments(t *testing.T) {
	for _, args := range [][]string{
		{"stable", "preview"},
		{"--channel", "rc"},
		{"--channel"},
		{"--channel="},
	} {
		if _, err := parseCLIUpgradeSyntax(args); err == nil {
			t.Errorf("parseCLIUpgradeSyntax(%q) unexpectedly succeeded", args)
		}
	}
}
