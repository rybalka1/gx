package gx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompletionUsesOnlyLocalData(t *testing.T) {
	runner := &fakeRunner{outputFunc: func(key string) (string, error) {
		if strings.HasPrefix(key, "ssh") {
			t.Fatal("completion attempted SSH")
		}
		return "GX_PREFIX=p.\nGX_CURRENT=\np.project\nforeign\n", nil
	}}
	app, out, _ := testApp(t, runner)
	for _, test := range []struct {
		args    []string
		want    string
		noProbe bool
	}{
		{[]string{"_complete", "attach", "p"}, "project\n", false},
		{[]string{"_complete", "attach", "--host", "remote", ""}, "--labels", true},
		{[]string{"_complete", "attach", "main", "--", ""}, "", true},
		{[]string{"_complete", "configure", "--shell", ""}, "bash\nfish\nzsh\n", true},
	} {
		out.Reset()
		runner.calls = nil
		if err := app.Run(context.Background(), test.args); err != nil {
			t.Fatal(err)
		}
		if test.want == "" && out.Len() != 0 || !strings.Contains(out.String(), test.want) {
			t.Fatalf("%v: %q", test.args, out.String())
		}
		if test.noProbe && len(runner.calls) > 0 {
			t.Fatalf("unexpected process: %v", runner.calls)
		}
	}
}

func TestCompletionScriptsParse(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		if _, err := exec.LookPath(shell); err != nil {
			continue
		}
		script, _ := completionScript(shell)
		path := filepath.Join(t.TempDir(), "completion")
		os.WriteFile(path, []byte(script), 0600)
		if out, err := exec.Command(shell, "-n", path).CombinedOutput(); err != nil {
			t.Fatalf("%s: %s %v", shell, out, err)
		}
	}
}

func TestCompletionZshPreservesArguments(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh is not installed")
	}
	dir := t.TempDir()
	argsPath := filepath.Join(dir, "args")
	t.Setenv("GX_COMPLETION_ARGS", argsPath)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	fake := "#!/bin/sh\nprintf '%s\\000' \"$@\" > \"$GX_COMPLETION_ARGS\"\nprintf 'candidate\\n'\n"
	if err := os.WriteFile(filepath.Join(dir, "gx"), []byte(fake), 0755); err != nil {
		t.Fatal(err)
	}
	script, err := completionScript("zsh")
	if err != nil {
		t.Fatal(err)
	}
	harness := "compdef() { :; }; compadd() { :; };\n" + script + "\nwords=(gx \"$@\"); CURRENT=${#words}; _gx_complete\n"
	for _, words := range [][]string{
		{"attach", "project"},
		{"configure", "--shell", ""},
		{"attach", "--labels", "project=a role=b", ""},
		{"attach", "project", "--", "a 'quoted' argument"},
	} {
		t.Run(strings.Join(words, "/"), func(t *testing.T) {
			args := append([]string{"-f", "-c", harness, "gx-completion-test"}, words...)
			if out, err := exec.Command("zsh", args...).CombinedOutput(); err != nil {
				t.Fatalf("completion: %v: %s", err, out)
			}
			got, err := os.ReadFile(argsPath)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Join(append([]string{"_complete"}, words...), "\x00") + "\x00"
			if string(got) != want {
				t.Fatalf("completion argv = %q, want %q", got, want)
			}
		})
	}
}

func TestCompletionPreservesEmptyCurrentWord(t *testing.T) {
	for _, shell := range []string{"bash", "fish"} {
		t.Run(shell, func(t *testing.T) {
			if _, err := exec.LookPath(shell); err != nil {
				t.Skip(shell + " unavailable")
			}
			dir := t.TempDir()
			t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
			argsPath := filepath.Join(dir, "args")
			t.Setenv("GX_COMPLETION_ARGS", argsPath)
			if err := os.WriteFile(filepath.Join(dir, "gx"), []byte("#!/bin/sh\nprintf '%s\\000' \"$@\" > \"$GX_COMPLETION_ARGS\"\nprintf bash\\n\n"), 0755); err != nil {
				t.Fatal(err)
			}
			script, _ := completionScript(shell)
			script += "\nCOMP_WORDS=(gx configure --shell ''); COMP_CWORD=3; _gx_complete"
			if shell == "fish" {
				script, _ = completionScript(shell)
				script += "\ncomplete -C 'gx configure --shell '"
			}
			cmd := exec.Command(shell, "-c", script)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("completion: %s %v", out, err)
			}
			got, err := os.ReadFile(argsPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "_complete\x00configure\x00--shell\x00\x00" {
				t.Fatalf("empty word lost: %q", got)
			}
		})
	}
}
