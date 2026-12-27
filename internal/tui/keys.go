package tui

import "github.com/charmbracelet/bubbles/key"

type keyMap struct {
	Up           key.Binding
	Down         key.Binding
	PageUp       key.Binding
	PageDown     key.Binding
	Select       key.Binding
	SelectAll    key.Binding
	SelectEco    key.Binding
	SelectStale  key.Binding
	Search       key.Binding
	Sort         key.Binding
	ToggleTier   key.Binding
	ToggleIgnore key.Binding
	CycleCat     key.Binding
	Preview      key.Binding
	Trash        key.Binding
	Nuke         key.Binding
	Rescan       key.Binding
	CycleTheme   key.Binding
	OpenEditor   key.Binding
	OpenTerminal key.Binding
	OpenFiles    key.Binding
	TabNext      key.Binding
	TabPrev      key.Binding
	Help         key.Binding
	Quit         key.Binding
}

var keys = keyMap{
	Up:           key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
	Down:         key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
	PageUp:       key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("pgup", "page up")),
	PageDown:     key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("pgdn", "page dn")),
	Select:       key.NewBinding(key.WithKeys(" "), key.WithHelp("space", "toggle")),
	SelectAll:    key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "all")),
	SelectEco:    key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "ecosystem")),
	SelectStale:  key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "stale")),
	Search:       key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
	Sort:         key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort")),
	ToggleTier:   key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "safe/deep")),
	ToggleIgnore: key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "ignored")),
	CycleCat:     key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "category")),
	Preview:      key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "inspect")),
	Trash:        key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "trash")),
	Nuke:         key.NewBinding(key.WithKeys("X"), key.WithHelp("X", "nuke")),
	Rescan:       key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rescan")),
	CycleTheme:   key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "theme")),
	OpenEditor:   key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "editor")),
	OpenTerminal: key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "terminal")),
	OpenFiles:    key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "reveal")),
	TabNext:      key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next tab")),
	TabPrev:      key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("S-tab", "prev tab")),
	Help:         key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
	Quit:         key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
}
