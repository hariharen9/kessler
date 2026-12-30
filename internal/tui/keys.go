package tui

import "github.com/charmbracelet/bubbles/key"

type keyMap struct {
	Up           key.Binding
	Down         key.Binding
	PageUp       key.Binding
	PageDown     key.Binding
	First        key.Binding
	Last         key.Binding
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
	Up:           key.NewBinding(key.WithKeys("up", "k")),
	Down:         key.NewBinding(key.WithKeys("down", "j")),
	PageUp:       key.NewBinding(key.WithKeys("pgup", "ctrl+u")),
	PageDown:     key.NewBinding(key.WithKeys("pgdown", "ctrl+d")),
	First:        key.NewBinding(key.WithKeys("g", "home")),
	Last:         key.NewBinding(key.WithKeys("G", "end")),
	Select:       key.NewBinding(key.WithKeys(" ")),
	SelectAll:    key.NewBinding(key.WithKeys("a")),
	SelectEco:    key.NewBinding(key.WithKeys("e")),
	SelectStale:  key.NewBinding(key.WithKeys("S")),
	Search:       key.NewBinding(key.WithKeys("/")),
	Sort:         key.NewBinding(key.WithKeys("s")),
	ToggleTier:   key.NewBinding(key.WithKeys("t")),
	ToggleIgnore: key.NewBinding(key.WithKeys("i")),
	CycleCat:     key.NewBinding(key.WithKeys("c")),
	Preview:      key.NewBinding(key.WithKeys("p")),
	Trash:        key.NewBinding(key.WithKeys("enter")),
	Nuke:         key.NewBinding(key.WithKeys("X")),
	Rescan:       key.NewBinding(key.WithKeys("r")),
	CycleTheme:   key.NewBinding(key.WithKeys("T")),
	OpenEditor:   key.NewBinding(key.WithKeys("o")),
	OpenTerminal: key.NewBinding(key.WithKeys("t")),
	OpenFiles:    key.NewBinding(key.WithKeys("f")),
	TabNext:      key.NewBinding(key.WithKeys("tab")),
	TabPrev:      key.NewBinding(key.WithKeys("shift+tab")),
	Help:         key.NewBinding(key.WithKeys("?")),
	Quit:         key.NewBinding(key.WithKeys("q", "ctrl+c")),
}
