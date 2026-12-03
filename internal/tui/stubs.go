package tui

import tea "charm.land/bubbletea/v2"

type stubPage struct{ n string }

func (s stubPage) name() string                 { return s.n }
func (s stubPage) update(*App, tea.Msg) tea.Cmd { return nil }
func (s stubPage) view(*App, int, int) string   { return s.n }
func (s stubPage) help() string                 { return "" }
func (s stubPage) capturing() bool              { return false }
func newMacrosPage(*App) page                   { return stubPage{"Macros"} }
func newHEPage(*App) page                       { return stubPage{"Hall effect"} }
func newKeySettingsPage(*App) page              { return stubPage{"Key settings"} }
func newSettingsPage(*App) page                 { return stubPage{"Settings"} }
func newTestsPage(*App) page                    { return stubPage{"Tests"} }
func newReceiverPage(*App) page                 { return stubPage{"Receiver"} }
