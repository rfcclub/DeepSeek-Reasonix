package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/pflag"

	"reasonix/internal/base/i18n"
	"reasonix/internal/platform/endpoint"
)

type cliReleaseChannel string

const cliReleaseStable cliReleaseChannel = "stable"

func parseCLIReleaseChannel(value string) (cliReleaseChannel, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", string(cliReleaseStable), "preview", "canary", "beta", "next":
		return cliReleaseStable, nil
	default:
		return "", fmt.Errorf("release channel %q is unsupported; Reasonix now uses the official release", value)
	}
}

type cliUpgradeSyntax struct {
	helpRequested bool
	helpText      string
}

// parseCLIUpgradeSyntax still accepts every argument form scripts pass, so a
// script learns why upgrade refuses rather than that its flags are unknown.
func parseCLIUpgradeSyntax(args []string) (cliUpgradeSyntax, error) {
	fs := pflag.NewFlagSet("upgrade", pflag.ContinueOnError)
	fs.SetInterspersed(true)
	var parseOutput bytes.Buffer
	fs.SetOutput(&parseOutput)
	fs.Bool("check", false, "check for updates without installing")
	fs.Bool("force", false, "reinstall even if already on the latest version")
	channelValue := fs.String("channel", "", "deprecated compatibility option; updates use the official release")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			return cliUpgradeSyntax{helpRequested: true, helpText: parseOutput.String()}, nil
		}
		return cliUpgradeSyntax{}, err
	}

	var positional *cliReleaseChannel
	if rest := fs.Args(); len(rest) > 1 {
		return cliUpgradeSyntax{}, fmt.Errorf("upgrade accepts at most one deprecated positional channel")
	} else if len(rest) == 1 {
		channel, err := parseCLIReleaseChannel(rest[0])
		if err != nil || strings.TrimSpace(rest[0]) == "" {
			if err == nil {
				err = fmt.Errorf("channel is required")
			}
			return cliUpgradeSyntax{}, err
		}
		positional = &channel
	}

	if fs.Changed("channel") {
		if strings.TrimSpace(*channelValue) == "" {
			return cliUpgradeSyntax{}, fmt.Errorf("--channel requires a legacy channel value")
		}
		channel, err := parseCLIReleaseChannel(*channelValue)
		if err != nil {
			return cliUpgradeSyntax{}, err
		}
		if positional != nil && *positional != channel {
			return cliUpgradeSyntax{}, fmt.Errorf("conflicting release channels: positional %q and --channel %q", *positional, channel)
		}
	}
	return cliUpgradeSyntax{}, nil
}

// upgradeRefusal answers what upgrade can: its usage when asked, otherwise
// endpoint.ErrUnavailable. This build has no release source to install from,
// so nothing here contacts a server.
func upgradeRefusal(args []string) (string, error) {
	syntax, err := parseCLIUpgradeSyntax(args)
	if err != nil {
		return "", err
	}
	if syntax.helpRequested {
		return syntax.helpText, nil
	}
	return "", fmt.Errorf("upgrade: %w", endpoint.ErrUnavailable)
}

// upgradeCommand handles `reasonix upgrade` (and `reasonix update`).
func upgradeCommand(args []string) int {
	help, err := upgradeRefusal(args)
	switch {
	case errors.Is(err, endpoint.ErrUnavailable):
		fmt.Fprintln(os.Stderr, i18n.M.ErrorPrefix, err)
		return 1
	case err != nil:
		fmt.Fprintln(os.Stderr, i18n.M.ErrorPrefix, err)
		return 2
	}
	fmt.Fprint(os.Stdout, help)
	return 0
}
