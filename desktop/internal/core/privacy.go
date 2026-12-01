package core

import (
	"reflect"
	"regexp"

	"github.com/auth-com-br/tend/internal/prefs"
	"github.com/auth-com-br/tend/internal/privacy"
	"github.com/auth-com-br/tend/internal/proto"
)

// Hiding names is the terminal's prefix+V in the window: spaces, agents,
// tabs, groups and companies read "espaço 2", "agente 3" for a recording
// (internal/privacy). The names are swapped here, in the state the window is
// sent, rather than blurred in QML: the palette searches what it is sent,
// menus and notifications are text QML does not draw, and a blurred name is
// still in the state for anything that reads it. WhatsApp's contacts are the
// exception, blurred in its QML: they are not the session's, and the owner
// asked for them blurred.

// TogglePrivacy hides the names, or shows them again.
func (s *Session) TogglePrivacy() {
	s.mu.Lock()
	s.privacy = !s.privacy
	on := s.privacy
	s.mu.Unlock()
	prefs.SavePrivacy(on)
	if on {
		s.say("names hidden (Ctrl+Shift+X to show them)")
	} else {
		s.say("names shown")
	}
	s.stateChanged()
}

// namesLocked is the names as the window shows them now: nil, the real ones,
// unless they are being hidden. The caller holds the lock.
func (s *Session) namesLocked() *privacy.Names {
	if !s.privacy {
		return nil
	}
	return privacy.For(&s.snap)
}

// sidebarNames is the sidebar package's way to the names of a snapshot,
// built once per state; nil while names are shown.
func sidebarNames(n *privacy.Names) func(*proto.SessionSnapshot) *privacy.Names {
	if !n.On() {
		return nil
	}
	return func(*proto.SessionSnapshot) *privacy.Names { return n }
}

// renameKinds are the prompts that open with the name being changed in the
// field, which the window cannot show and cannot swap: it is the text being
// edited, and an alias in it would be what a bare enter saves.
var renameKinds = map[string]bool{
	promptRenameGroup: true, promptRenameTab: true, promptRenameSpace: true, promptGroupDir: true,
}

// hideNamesInState swaps what is left once the state is built: the parts
// that are free text — menus, a prompt's title, the toasts, the companies
// and spending screens. What the sidebar package lays out, the cards and the
// tabs were built with the aliases already. Copies are changed, never the
// session's own menu or prompt, which turning the mode off must find intact.
func hideNamesInState(st *State, n *privacy.Names) {
	if !n.On() {
		return
	}
	if st.Menu != nil {
		m := *st.Menu
		m.Title = n.Text(m.Title)
		m.Items = append([]string(nil), m.Items...)
		for i := range m.Items {
			m.Items[i] = n.Text(m.Items[i])
		}
		st.Menu = &m
	}
	if st.Prompt != nil {
		p := *st.Prompt
		p.Title = n.Text(p.Title)
		if renameKinds[p.Kind] {
			p.Text = ""
		}
		st.Prompt = &p
	}
	st.Company = n.Text(st.Company)
	for i := range st.Toasts {
		st.Toasts[i].Title, st.Toasts[i].Body = n.Text(st.Toasts[i].Title), n.Text(st.Toasts[i].Body)
	}
	// The screens below are built for each state, not kept: changing them in
	// place changes nothing the session holds.
	textAll(reflect.ValueOf(st.CompaniesScreen), n)
	textAll(reflect.ValueOf(st.Spending), n)
	hideContactsInTasks(st)
}

// contactInTask is how a task made from a WhatsApp message names the person
// (whatsAppEdit): "WhatsApp: Maria" as a title with no text to use, "From
// Maria on WhatsApp:" atop its notes. The person is not the session's, so
// Names does not know them; the shape of the sentence does.
var (
	contactTitle = regexp.MustCompile(`^WhatsApp: .+$`)
	contactNotes = regexp.MustCompile(`From [^\n]+? on WhatsApp:`)
)

func hideContact(s string) string {
	s = contactTitle.ReplaceAllString(s, "WhatsApp: •••••")
	return contactNotes.ReplaceAllString(s, "From ••••• on WhatsApp:")
}

// hideContactsInTasks takes the WhatsApp contact out of what the agenda and
// the dock's task list draw. Only rows drawn are changed: the agenda's edit
// form is what a save sends back, and an alias there would be saved over the
// real name.
func hideContactsInTasks(st *State) {
	if a := st.Agenda; a != nil {
		items := func(list []AgendaItem) {
			for i := range list {
				list[i].Title = hideContact(list[i].Title)
				if list[i].Link != "" {
					list[i].Link = "•••••"
				}
			}
		}
		items(a.NoDate)
		items(a.Overdue)
		for i := range a.Days {
			items(a.Days[i].AllDay)
			items(a.Days[i].Timed)
		}
	}
	if d := st.Dock; d != nil {
		for i := range d.Tasks {
			d.Tasks[i].Title, d.Tasks[i].Notes = hideContact(d.Tasks[i].Title), hideContact(d.Tasks[i].Notes)
		}
	}
}

// textAll passes every string a value holds through n.Text.
func textAll(v reflect.Value, n *privacy.Names) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			textAll(v.Elem(), n)
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString(n.Text(v.String()))
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			textAll(v.Field(i), n)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			textAll(v.Index(i), n)
		}
	}
}
