package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/zorveus/zorveus-cli/internal/auth"
	"github.com/zorveus/zorveus-cli/internal/problem"
)

func promptDirectoryOrganization(ctx context.Context, settings *flags, dependencies Dependencies, reader io.Reader, output io.Writer, login auth.LoginSummary) error {
	input := &setupInput{ctx: ctx, reader: bufio.NewReader(reader), output: output, color: terminalColors(settings, dependencies.ErrorIsTerminal)}
	if err := input.ui().success("Signed in to " + terminalText(auth.OrganizationLabel(login.OrganizationName, login.Organization))); err != nil {
		return err
	}
	approved, err := input.confirm("Use this organization for this directory?", true)
	if err != nil && problem.Safe(err).Code == "setup_canceled" {
		return problem.New("directory_selection_canceled", "Login saved. This directory's organization was not changed.", 130)
	}
	if err != nil || !approved {
		return err
	}
	return dependencies.Auth.SetDirectoryLogin(ctx, auth.LoginReference{APIOrigin: login.APIOrigin, Organization: login.Organization})
}

func organizationPicker(settings *flags, dependencies Dependencies, reader io.Reader, output io.Writer) func(context.Context, []auth.LoginReference) (auth.LoginReference, error) {
	return func(ctx context.Context, choices []auth.LoginReference) (auth.LoginReference, error) {
		input := &setupInput{ctx: ctx, reader: bufio.NewReader(reader), output: output, color: terminalColors(settings, dependencies.ErrorIsTerminal)}
		saved, err := dependencies.Auth.Store.Read()
		if err != nil {
			return auth.LoginReference{}, err
		}
		if _, err := fmt.Fprintln(output, "  Choose a login for this directory:\n  1. Connect a new organization (default)"); err != nil {
			return auth.LoginReference{}, outputError(err)
		}
		for index, choice := range choices {
			name := ""
			for _, login := range saved.Logins {
				if login.Organization == choice.Organization && login.APIOrigin == choice.APIOrigin {
					name = login.OrganizationName
					break
				}
			}
			if _, err := fmt.Fprintf(output, "  %d. Use saved login: %s  %s\n", index+2, terminalText(auth.OrganizationLabel(name, choice.Organization)), terminalText(choice.APIOrigin)); err != nil {
				return auth.LoginReference{}, outputError(err)
			}
		}
		for {
			answer, err := input.ask("Login number", "1")
			if err != nil {
				return auth.LoginReference{}, err
			}
			index, err := strconv.Atoi(answer)
			if err == nil && index == 1 {
				return auth.LoginReference{}, nil
			}
			if err == nil && index > 1 && index <= len(choices)+1 {
				return choices[index-2], nil
			}
			input.ui().warning("Enter a number from the list.")
		}
	}
}
