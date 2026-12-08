package ui

import "strings"

var logoGlyphs = map[rune][]string{
	'M': {"█   █", "██ ██", "█ █ █", "█   █", "█   █"},
	'V': {"█   █", "█   █", "█   █", " █ █ ", "  █  "},
	'N': {"█   █", "██  █", "█ █ █", "█  ██", "█   █"},
	'R': {"████ ", "█   █", "████ ", "█  █ ", "█   █"},
	'E': {"█████", "█    ", "████ ", "█    ", "█████"},
	'P': {"████ ", "█   █", "████ ", "█    ", "█    "},
	'O': {" ███ ", "█   █", "█   █", "█   █", " ███ "},
	'-': {"     ", "     ", "█████", "     ", "     "},
	'T': {"█████", "  █  ", "  █  ", "  █  ", "  █  "},
	'U': {"█   █", "█   █", "█   █", "█   █", " ███ "},
	'I': {"█████", "  █  ", "  █  ", "  █  ", "█████"},
	'C': {" ████", "█    ", "█    ", "█    ", " ████"},
	'A': {" ███ ", "█   █", "█████", "█   █", "█   █"},
	'L': {"█    ", "█    ", "█    ", "█    ", "█████"},
	'S': {" ████", "█    ", " ███ ", "    █", "████ "},
	'H': {"█   █", "█   █", "█████", "█   █", "█   █"},
	' ': {"     ", "     ", "     ", "     ", "     "},
}

var logoWords = []string{"MVN CENTRAL", "SEARCH"}

func logo() string {
	width := 0
	for _, word := range logoWords {
		width = max(width, len([]rune(word))*6)
	}

	var lines []string
	for i, word := range logoWords {
		if i > 0 {
			lines = append(lines, "")
		}
		for _, line := range strings.Split(renderWord(word), "\n") {
			pad := (width - len([]rune(line))) / 2
			lines = append(lines, strings.Repeat(" ", pad)+line)
		}
	}
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

func renderWord(word string) string {
	rows := make([]string, 5)
	for _, char := range word {
		for i, line := range logoGlyphs[char] {
			rows[i] += line + " "
		}
	}
	return strings.Join(rows, "\n")
}
