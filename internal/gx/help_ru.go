package gx

import (
	_ "embed"
	"errors"
	"strings"
)

//go:embed zmx_help_ru.md
var helpRU string

func russianHelp(section string) (string, error) {
	section = strings.ToLower(strings.TrimSpace(section))
	if section == "" {
		return helpRU, nil
	}
	aliases := map[string]string{
		"root":        "root-сессии gx",
		"doctor":      "диагностика gx",
		"list":        "диагностика gx",
		"gx":          "команды gx",
		"команды":     "команды zmx",
		"сессии":      "подключение и отключение",
		"attach":      "подключение и отключение",
		"run":         "запуск команд",
		"send":        "ввод и вывод",
		"ssh":         "работа через ssh",
		"host":        "работа через ssh",
		"сокеты":      "каталог сокетов",
		"переменные":  "переменные окружения",
		"ограничения": "известные ограничения",
		"completion":  "автодополнение",
		"completions": "автодополнение",
		"print-env":   "обновление окружения клиентов",
		"окружение":   "обновление окружения клиентов",
		"nested":      "вложенные сессии",
		"вложенные":   "вложенные сессии",
	}
	if alias, ok := aliases[section]; ok {
		section = alias
	}

	lines := strings.Split(helpRU, "\n")
	start := -1
	for index, line := range lines {
		if strings.HasPrefix(line, "## ") && strings.ToLower(strings.TrimSpace(strings.TrimPrefix(line, "## "))) == section {
			start = index
			break
		}
	}
	if start < 0 {
		return "", errors.New("неизвестный раздел русской справки: " + section)
	}
	end := len(lines)
	for index := start + 1; index < len(lines); index++ {
		if strings.HasPrefix(lines[index], "## ") {
			end = index
			break
		}
	}
	return strings.Join(lines[start:end], "\n") + "\n", nil
}
