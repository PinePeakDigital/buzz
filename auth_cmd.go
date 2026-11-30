package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unicode"

	"github.com/charmbracelet/x/term"
)

// printAuthHelp prints usage for the `buzz auth` command group.
func printAuthHelp() {
	fmt.Println("buzz auth - Manage Beeminder authentication")
	fmt.Println("")
	fmt.Println("USAGE:")
	fmt.Println("  buzz auth login                   Authenticate by pasting your API credentials")
	fmt.Println("  buzz auth list                    List authenticated accounts")
	fmt.Println("  buzz auth logout <username>       Remove an account's credentials")
	fmt.Println("  buzz auth help                    Show this help message")
	fmt.Println("")
	fmt.Println("Logging in as a new username adds it alongside your existing accounts;")
	fmt.Println("goals from every account are shown together. Where a goal slug exists on")
	fmt.Println("more than one account, name the account explicitly: buzz add alice/read 1")
}

// handleAuthCommand dispatches `buzz auth <subcommand>`.
func handleAuthCommand() {
	if len(os.Args) < 3 {
		printAuthHelp()
		os.Exit(1)
	}

	switch os.Args[2] {
	case "login":
		handleAuthLoginCommand()
	case "list":
		os.Exit(runAuthListCommand(os.Stdout, os.Stderr))
	case "logout":
		os.Exit(runAuthLogoutCommand(os.Args[3:], os.Stdout, os.Stderr))
	case "help", "-h", "--help":
		printAuthHelp()
	default:
		fmt.Printf("Unknown auth subcommand: %s\n", os.Args[2])
		printAuthHelp()
		os.Exit(1)
	}
}

// handleAuthLoginCommand reads Beeminder credentials interactively from stdin
// and saves them. Reading from stdin (rather than command-line arguments) keeps
// the auth token out of shell history. It also works with piped input, so
// `buzz auth login < creds.json` is supported for scripting.
func handleAuthLoginCommand() {
	fmt.Println("Beeminder Authentication")
	fmt.Println("")
	fmt.Println("Paste your Beeminder API credentials in JSON format.")
	fmt.Println("Get them from: https://www.beeminder.com/api/v1/auth_token.json")
	fmt.Println("")
	fmt.Println(`Format: {"username":"your_username","auth_token":"your_token"}`)
	interactive := term.IsTerminal(os.Stdin.Fd())
	fmt.Print(credentialsPrompt(interactive))

	input, hidden, err := readCredentialsInput(os.Stdin)
	if err != nil {
		if interactive {
			// No echo, so no newline after the prompt: keep the error off it.
			fmt.Fprintln(os.Stderr)
		}
		fmt.Fprintf(os.Stderr, "Error: failed to read credentials: %s\n", err)
		os.Exit(1)
	}
	if hidden {
		// No echo means the Enter keypress produced no newline either.
		fmt.Println("")
	}

	if _, err := parseAndSaveCredentials(input); err != nil {
		if hidden && looksLikeTruncatedPaste(input) {
			err = errors.New("input looks incomplete; paste the credentials JSON on one line")
		}
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		os.Exit(1)
	}

	if hidden {
		fmt.Printf("✓ Saved token for %s\n", credentialsUsername(input))
		return
	}

	fmt.Println("")
	fmt.Println("✓ Authentication successful! Credentials saved to ~/.buzzrc")
}

// runAuthListCommand prints the configured accounts, primary first. It is the
// only way to see what `buzz auth login` has accumulated without opening
// ~/.buzzrc, and deliberately prints no tokens.
func runAuthListCommand(stdout, stderr io.Writer) int {
	if !ConfigExists() {
		fmt.Fprintln(stderr, "Error: No configuration found. Please run 'buzz auth login' to authenticate.")
		return 1
	}
	config, err := LoadConfig()
	if err != nil {
		fmt.Fprintf(stderr, "Error: Failed to load config: %s\n", redactError(err))
		return 1
	}
	for i, c := range config.accountConfigs() {
		if i == 0 {
			fmt.Fprintf(stdout, "%s (primary)\n", c.Username)
			continue
		}
		fmt.Fprintln(stdout, c.Username)
	}
	return 0
}

// runAuthLogoutCommand removes one account's credentials by username. Removing
// the primary promotes the next account in its place; removing the last one
// leaves buzz unauthenticated.
func runAuthLogoutCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "Usage: buzz auth logout <username>")
		return 1
	}
	if !ConfigExists() {
		fmt.Fprintln(stderr, "Error: No configuration found.")
		return 1
	}
	config, err := LoadConfig()
	if err != nil {
		fmt.Fprintf(stderr, "Error: Failed to load config: %s\n", redactError(err))
		return 1
	}
	if !config.removeAccount(args[0]) {
		fmt.Fprintf(stderr, "Error: No such account: %s\n", args[0])
		return 1
	}
	if err := SaveConfig(config); err != nil {
		fmt.Fprintf(stderr, "Error: Failed to save config: %s\n", redactError(err))
		return 1
	}
	fmt.Fprintf(stdout, "Removed account: %s\n", args[0])
	return 0
}

// credentialsPrompt returns the prompt shown before the credentials are read.
// Only the terminal path reads without echo, so only it carries the hint.
func credentialsPrompt(interactive bool) string {
	if interactive {
		return "(input hidden) > "
	}
	return "> "
}

// readCredentialsInput reads the pasted credentials from f. hidden reports
// that f is an interactive terminal and the input was read without echo, so
// the pasted text is not shown on screen. Only the first line is read from a
// terminal, and error messages built from the input are the caller's concern.
//
// When f is piped (not a terminal), the whole stream is read so
// pretty-printed/multiline JSON survives intact. A character device that is
// not a terminal falls back to a single line.
func readCredentialsInput(f *os.File) (input string, hidden bool, err error) {
	if term.IsTerminal(f.Fd()) {
		b, err := readHidden(f)
		if err != nil {
			return "", false, err
		}
		return string(b), true, nil
	}
	if fi, statErr := f.Stat(); statErr == nil && (fi.Mode()&os.ModeCharDevice) == 0 {
		b, err := io.ReadAll(f)
		if err != nil {
			return "", false, err
		}
		return string(b), false, nil
	}
	// ReadString returns io.EOF along with any data read before the stream
	// ended. Only treat it as a failure when nothing was read at all.
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && line == "" {
		return "", false, err
	}
	return line, false, nil
}

// looksLikeTruncatedPaste reports whether a single hidden-read line starts a
// JSON object but does not close it: the first line of pretty-printed JSON.
func looksLikeTruncatedPaste(input string) bool {
	t := strings.TrimSpace(input)
	return strings.HasPrefix(t, "{") && !strings.HasSuffix(t, "}")
}

// credentialsUsername extracts the username from already-validated
// credentials JSON, for the confirmation message.
func credentialsUsername(input string) string {
	var creds Account
	_ = json.Unmarshal([]byte(strings.TrimSpace(input)), &creds)
	// The username is printed to the terminal; drop control and invisible
	// formatting characters (bidi overrides, zero-width, line separators) so a
	// pasted blob cannot inject escape sequences or spoof the confirmation line.
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, creds.Username)
	return strings.TrimSpace(clean)
}

// readHidden reads a line from the terminal f without echo. The terminal is
// held in raw (no-echo) mode through the read and a drain of the rest of a
// multi-line paste, and restored by a defer, so echo is never back on while
// pasted bytes are still arriving. The restore does not run if a signal kills
// the process, which would leave the shell in no-echo mode, so SIGINT, SIGTERM
// and SIGHUP are caught until readHidden returns to restore the terminal state
// and exit with the conventional 128+signal status (130 for Ctrl-C). Best
// effort: a signal that arrives after readHidden returns is dropped.
func readHidden(f *os.File) ([]byte, error) {
	fd := f.Fd()
	// Raw mode keeps echo off until the drain below has finished.
	// ReadPassword saves and restores the state it finds, which is this one,
	// so echo is never back on while the rest of a paste is still arriving.
	state, stateErr := term.MakeRaw(fd)
	if stateErr == nil {
		defer term.Restore(fd, state) //nolint:errcheck // also covers error and panic exits
	}
	sigs := make(chan os.Signal, 1)
	watched := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) { // keep nohup's SIGHUP ignore intact
		watched = append(watched, syscall.SIGHUP)
	}
	signal.Notify(sigs, watched...)
	done := make(chan struct{})
	defer func() {
		signal.Stop(sigs)
		close(done)
	}()
	go func() {
		select {
		case sig := <-sigs:
			select {
			case <-done:
				return // the read already finished; nothing to abort
			default:
			}
			if stateErr == nil {
				_ = term.Restore(fd, state)
			}
			fmt.Fprintln(os.Stderr)
			code := 130
			if n, ok := sig.(syscall.Signal); ok {
				code = 128 + int(n)
			}
			os.Exit(code)
		case <-done:
		}
	}()
	b, err := term.ReadPassword(fd)
	// ReadPassword stops at the first newline; drop the rest of a multi-line
	// paste, queued or still arriving, so the shell does not read it (it would
	// include the auth token). Echo is still off here when MakeRaw succeeded.
	// The signal-exit path is not covered, and Ctrl-C typed during the drain is
	// discarded rather than delivered.
	drainInput(fd, drainIdle, drainMax)
	return b, err
}
