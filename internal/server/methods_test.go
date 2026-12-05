package server

import (
	"slices"
	"testing"

	"github.com/auth-com-br/tend/internal/proto"
)

// TestEveryMethodServedIsKnownToTheClient: a method the server offers and
// proto.KnownMethods lacks makes a client of the same build think the
// server is ahead of it, and the TUI puts its "the server is newer" notice
// over the screen, taking every key. If it regresses, a fresh install looks
// mismatched to itself; group.new, added to the server's list alone, did
// exactly that and stopped 28 end-to-end tests at a notice nobody drew.
func TestEveryMethodServedIsKnownToTheClient(t *testing.T) {
	for _, m := range Methods {
		if !slices.Contains(proto.KnownMethods, m) {
			t.Errorf("the server offers %q, which proto.KnownMethods does not list", m)
		}
	}
	if ahead, behind := proto.Compare(Methods); ahead || behind {
		t.Errorf("a server and client of one build disagree: server ahead %v, client ahead %v", ahead, behind)
	}
}
