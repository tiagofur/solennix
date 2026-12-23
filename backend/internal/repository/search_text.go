package repository

import "fmt"

const (
	accentedLetters = "áàäâãéèëêíìïîóòöôõúùüûñç"
	plainLetters    = "aaaaaeeeeiiiiooooouuuunc"
)

// matchesText returns a SQL condition that is true when column contains param,
// ignoring case and accents ("jardin" finds "Jardín"). Both arguments are SQL
// fragments and must never carry user input.
func matchesText(column, param string) string {
	return fmt.Sprintf("%s LIKE '%%' || %s || '%%'", plainText(column), plainText(param+"::text"))
}

func plainText(expression string) string {
	return fmt.Sprintf("translate(lower(%s), '%s', '%s')", expression, accentedLetters, plainLetters)
}
