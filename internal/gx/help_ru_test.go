package gx

import (
	"strings"
	"testing"
)

func TestRussianManualMatchesPinnedZMXCommands(t *testing.T) {
	if !strings.Contains(helpRU, "zmx 1.0.2") {
		t.Fatal("Russian manual is not tied to pinned zmx 1.0.2")
	}
	commands := []string{
		"zmx attach [--labels \"k=v ...\"] <name> [command...]",
		"zmx run <name> [-d] [command...]",
		"zmx send <name> <text...>",
		"zmx print <name> <text...>",
		"zmx write <name> <file_path>",
		"zmx detach",
		"zmx list|ls [--short]",
		"zmx get <name>",
		"zmx set <name> k=v ...",
		"zmx clear <name>",
		"zmx print-env [-s] <name> [key]",
		"zmx kill <name>... [--force]",
		"zmx history <name> [--vt|--html] [--screen|--scrollback N]",
		"zmx wait <name>...",
		"zmx tail <name>...",
		"zmx completions <shell>",
		"zmx version",
		"zmx help",
	}
	for _, command := range commands {
		if !strings.Contains(helpRU, command) {
			t.Errorf("Russian manual missing command %q", command)
		}
	}
}

func TestRussianManualExplainsGXPrefixBoundary(t *testing.T) {
	if strings.Contains(helpRU, "`gx d.runner` использует этот механизм автоматически") {
		t.Fatal("Russian manual describes removed gx prefix shortcut")
	}
	if !strings.Contains(helpRU, "`gx` не настраивает и не выводит `ZMX_SESSION_PREFIX`") {
		t.Fatal("Russian manual does not explain gx prefix boundary")
	}
}

func TestRussianHelpSections(t *testing.T) {
	section, err := russianHelp("ssh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(section, "## Работа через SSH") || strings.Contains(section, "## Каталог сокетов") {
		t.Fatalf("unexpected section:\n%s", section)
	}
	if env, err := russianHelp("print-env"); err != nil || !strings.HasPrefix(env, "## Обновление окружения клиентов") {
		t.Fatalf("print-env section = %q, %v", env, err)
	}
	if nested, err := russianHelp("nested"); err != nil || !strings.HasPrefix(nested, "## Вложенные сессии") {
		t.Fatalf("nested section = %q, %v", nested, err)
	}
	if _, err := russianHelp("missing"); err == nil {
		t.Fatal("expected unknown section error")
	}
}

func TestRussianGuideCoversGXInterfaces(t *testing.T) {
	for section, command := range map[string]string{"root": "gx root --host server", "doctor": "gx doctor server --sessions", "list": "gx list --short", "gx": "gx completions bash|zsh|fish"} {
		text, err := russianHelp(section)
		if err != nil || !strings.Contains(text, command) {
			t.Errorf("section %s: %s %v", section, text, err)
		}
	}
	if strings.Contains(helpRU, "gx --no-auto-install dev-box") {
		t.Fatal("guide contains invalid shorthand")
	}
	if !strings.Contains(helpRU, "не атомарны") {
		t.Fatal("guide promises atomic labels during internal switch")
	}
}
