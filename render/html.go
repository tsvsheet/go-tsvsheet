package render

import (
	"html"
	"strings"
)

// html returns the HTML form of the table.
func (t Table) html() text {
	rows := make([]string, len(t.grid))
	for i, row := range t.grid {
		rows[i] = htmlRow(row, t.element(i))
	}
	return text(`<table class="` + html.EscapeString(string(t.class)) + `">` + "\n" + t.sections(rows) + "</table>\n")
}

// element is the HTML element of a cell.
type element string

// element returns th for a cell of a declared header row, and td for another cell.
func (t Table) element(row int) element {
	if t.headers[row+1] {
		return "th"
	}
	return "td"
}

// sections puts the header rows at the top in a thead, and the other rows in a tbody. A
// table without such rows has no sections. A header row further down stays in its place.
func (t Table) sections(rows []string) string {
	top := 0
	for top < len(rows) && t.headers[top+1] {
		top++
	}
	if top == 0 {
		return strings.Join(rows, "")
	}
	head := "<thead>\n" + strings.Join(rows[:top], "") + "</thead>\n"
	if top == len(rows) {
		return head
	}
	return head + "<tbody>\n" + strings.Join(rows[top:], "") + "</tbody>\n"
}

// htmlRow returns one tr element.
func htmlRow(row []string, tag element) string {
	cells := make([]string, len(row))
	for i, cell := range row {
		cells[i] = "<" + string(tag) + ">" + html.EscapeString(cell) + "</" + string(tag) + ">"
	}
	return "<tr>" + strings.Join(cells, "") + "</tr>\n"
}
