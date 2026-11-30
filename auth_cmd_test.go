package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
)

// TestRunAuthListCommand covers the account listing. HOME is redirected to a
// temp dir so the real ~/.buzzrc is never touched.
func TestRunAuthListCommand(t *testing.T) {
	t.Run("lists the primary first", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		if err := SaveConfig(&Config{Username: "alice", AuthToken: "a", Accounts: []Account{{Username: "bob", AuthToken: "b"}}}); err != nil {
			t.Fatal(err)
		}

		var out, errOut bytes.Buffer
		if code := runAuthListCommand(&out, &errOut); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, errOut.String())
		}
		if got := out.String(); got != "alice (primary)\nbob\n" {
			t.Errorf("got %q", got)
		}
		if strings.Contains(out.String(), "a") && strings.Contains(out.String(), "auth_token") {
			t.Error("tokens must never be printed")
		}
	})

	t.Run("errors when no config exists", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		var out, errOut bytes.Buffer
		if code := runAuthListCommand(&out, &errOut); code != 1 {
			t.Errorf("want exit 1, got %d", code)
		}
		if !strings.Contains(errOut.String(), "auth login") {
			t.Errorf("stderr should point at auth login, got %q", errOut.String())
		}
	})
}

func TestRunAuthLogoutCommand(t *testing.T) {
	t.Run("removes a secondary account", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		if err := SaveConfig(&Config{Username: "alice", AuthToken: "a", Accounts: []Account{{Username: "bob", AuthToken: "b"}}}); err != nil {
			t.Fatal(err)
		}

		var out, errOut bytes.Buffer
		if code := runAuthLogoutCommand([]string{"bob"}, &out, &errOut); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, errOut.String())
		}
		config, err := LoadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if config.Username != "alice" || len(config.Accounts) != 0 {
			t.Errorf("got %+v, want alice alone", config)
		}
	})

	t.Run("removing the primary promotes the next account", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		if err := SaveConfig(&Config{Username: "alice", AuthToken: "a", Accounts: []Account{{Username: "bob", AuthToken: "b"}}}); err != nil {
			t.Fatal(err)
		}

		var out, errOut bytes.Buffer
		if code := runAuthLogoutCommand([]string{"alice"}, &out, &errOut); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, errOut.String())
		}
		config, err := LoadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if config.Username != "bob" || config.AuthToken != "b" || len(config.Accounts) != 0 {
			t.Errorf("got %+v, want bob promoted to primary", config)
		}
	})

	t.Run("removing the last account leaves no credentials", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		if err := SaveConfig(&Config{Username: "alice", AuthToken: "a"}); err != nil {
			t.Fatal(err)
		}

		var out, errOut bytes.Buffer
		if code := runAuthLogoutCommand([]string{"alice"}, &out, &errOut); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, errOut.String())
		}
		config, err := LoadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if config.hasCredentials() {
			t.Errorf("got %+v, want no credentials left", config)
		}
	})

	t.Run("rejects an unknown account and bad arg counts", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		if err := SaveConfig(&Config{Username: "alice", AuthToken: "a"}); err != nil {
			t.Fatal(err)
		}

		for _, args := range [][]string{{}, {"a", "b"}, {"carol"}} {
			var out, errOut bytes.Buffer
			if code := runAuthLogoutCommand(args, &out, &errOut); code != 1 {
				t.Errorf("args %v: want exit 1, got %d", args, code)
			}
		}
		// The config must be untouched by a failed logout.
		config, err := LoadConfig()
		if err != nil || config.Username != "alice" {
			t.Errorf("config should be unchanged, got %+v (%v)", config, err)
		}
	})
}

// TestReadCredentialsInputPiped covers the non-terminal path used by
// `buzz auth login < creds.json`: the whole stream is read, multiline JSON
// included, and nothing is treated as hidden terminal input.
func TestReadCredentialsInputPiped(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	const payload = "{\n  \"username\": \"alice\",\n  \"auth_token\": \"tok\"\n}\n"
	go func() {
		_, _ = w.WriteString(payload)
		_ = w.Close()
	}()
	got, hidden, err := readCredentialsInput(r)
	if err != nil {
		t.Fatal(err)
	}
	if hidden {
		t.Error("piped input must not be reported as hidden terminal input")
	}
	if got != payload {
		t.Errorf("got %q", got)
	}
	if u := credentialsUsername(got); u != "alice" {
		t.Errorf("username = %q", u)
	}
}

func TestInitialAuthModelMasksToken(t *testing.T) {
	if m := initialAuthModel(); m.textInput.EchoMode != textinput.EchoPassword {
		t.Errorf("EchoMode = %v, want EchoPassword", m.textInput.EchoMode)
	}
}

func TestCredentialsPrompt(t *testing.T) {
	if got := credentialsPrompt(true); got != "(input hidden) > " {
		t.Errorf("terminal prompt = %q", got)
	}
	if got := credentialsPrompt(false); got != "> " {
		t.Errorf("piped prompt = %q", got)
	}
}

func TestCredentialsUsername(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"plain", `{"username":"alice","auth_token":"t"}`, "alice"},
		{"surrounding whitespace", `{"username":"  alice ","auth_token":"t"}`, "alice"},
		{"invalid JSON", `not json`, ""},
		{"missing username", `{"auth_token":"t"}`, ""},
		{"C1 and bidi override dropped", `{"username":"a\u009bl\u202eice","auth_token":"t"}`, "alice"},
		{"control characters dropped", `{"username":"al\u001b[2Jice","auth_token":"t"}`, "al[2Jice"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := credentialsUsername(tc.in); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// A character device that is not a terminal takes the single-line fallback;
// /dev/null yields EOF with nothing read, which must be an error, not "".
func TestReadCredentialsInputCharDeviceEmpty(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	if _, hidden, err := readCredentialsInput(f); err == nil || hidden {
		t.Errorf("err = %v, hidden = %v; want an error and hidden=false", err, hidden)
	}
}

// The parse error is shown on screen, so it must not quote the input: a
// json.SyntaxError would print the first character of a pasted bare token.
func TestParseAndSaveCredentialsErrorDoesNotQuoteInput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_, err := parseAndSaveCredentials("SECRETTOKEN")
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "'S'") || strings.Contains(err.Error(), "invalid character") {
		t.Errorf("error quotes the input: %v", err)
	}
}

func TestLooksLikeTruncatedPaste(t *testing.T) {
	cases := map[string]bool{
		`{`:                                 true,
		`  {  `:                             true,
		`{"username":"a","auth_token":"b"}`: false,
		`{"username":"a",`:                  true,
		`SECRETTOKEN`:                       false,
		``:                                  false,
	}
	for in, want := range cases {
		if got := looksLikeTruncatedPaste(in); got != want {
			t.Errorf("looksLikeTruncatedPaste(%q) = %v, want %v", in, got, want)
		}
	}
}

// Only guards against a panic on a non-terminal fd (the ioctl fails with
// ENOTTY and is ignored). The request constants are checked by hand on a pty.
func TestDiscardPendingInputNonTTY(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	drainInput(r.Fd(), 10*time.Millisecond, 50*time.Millisecond)
}
