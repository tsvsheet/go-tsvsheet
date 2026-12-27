package render

import (
	"slices"
	"strings"
)

// asMarkdownText escapes a value for a cell of a Markdown table: each character that can
// start markup gets a backslash, and each line break is <br>.
var asMarkdownText = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "~", `\~`, "|", `\|`,
	"[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`, "&", `\&`,
	"\r\n", "<br>", "\n", "<br>", "\r", "<br>",
)

// markdown returns the Markdown form of the table. A table without rows has no form.
func (t Table) markdown() text {
	if len(t.grid) == 0 {
		return ""
	}
	width := 1
	for _, row := range t.grid {
		width = max(width, len(row))
	}
	lines := make([]string, 0, len(t.grid)+1)
	for _, row := range t.grid {
		cells := make([]string, width)
		for i, cell := range row {
			cells[i] = asMarkdownText.Replace(cell)
		}
		lines = append(lines, markdownLine(cells))
	}
	rule := markdownLine(slices.Repeat([]string{"---"}, width))
	return text(strings.Join(slices.Insert(lines, 1, rule), ""))
}

// markdownLine returns one line of a Markdown table.
func markdownLine(cells []string) string {
	return "| " + strings.Join(cells, " | ") + " |\n"
}
