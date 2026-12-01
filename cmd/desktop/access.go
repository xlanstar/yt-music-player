package main

import "github.com/egoist/mygo/ui"

// songAccess tells assistive technology what a song's row is: the list
// item holding it, a List's row, is named by the song alone ("Title by
// Artist"), not with its buttons and length, and the playing song's
// button, which takes the focus, is the current item.
func songAccess(row, button ui.Element, text *rowText, isCurrent bool) {
	// The list item reads the label of its first labelled element; with no
	// role, the row is no group of its own.
	row.Role(ui.RoleNone).Label(text.label)
	if isCurrent {
		button.Current(ui.CurrentItem)
	}
}
