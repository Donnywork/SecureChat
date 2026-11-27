package chat

import (
	"bytes"
	"encoding/json"
	"testing"

	pq "securechat/internal/crypto"
	"securechat/internal/vault"
)

func TestRoutingAndIdentityChanges(t *testing.T) {
	alice, bob, other := person(t, "Alice"), person(t, "Bob"), person(t, "Alice")
	must(t, bob.Accept(alice.Bundle))
	must(t, bob.Accept(other.Bundle))
	must(t, bob.SetText(other.Self.ID, "existing draft"))
	makePacket := func(m manifest, sender *Chat) []byte {
		t.Helper()
		raw, err := pack(m, nil)
		must(t, err)
		packet, err := pq.Seal(sender.keys, bob.keys.KEMCert, raw)
		must(t, err)
		return packet
	}
	m := manifest{Version: 1, ID: vault.RandomID(), Sender: alice.Self.ID, SignFP: alice.Self.SignFP, Identity: alice.Bundle, Recipient: bob.Self.ID, KEMFP: bob.Self.KEMFP, Created: "2026-11-05T13:30:00+01:00", Text: "same text"}
	p := makePacket(m, alice)
	_, err := bob.Receive(p)
	must(t, err)
	second := makePacket(m, alice)
	if bytes.Equal(p, second) {
		t.Fatal("expected independent encryption")
	}
	r, err := bob.Receive(second)
	must(t, err)
	if r.Status != "Duplicate" {
		t.Fatal(r.Status)
	}
	firstID := m.ID
	m.ID = vault.RandomID()
	m.Created = "2026-11-05T12:30:00Z"
	_, err = bob.Receive(makePacket(m, alice))
	must(t, err)
	messages, err := bob.Messages(alice.Self.ID)
	must(t, err)
	if len(messages) != 2 || messages[0].Created != messages[1].Created || messages[0].ID >= messages[1].ID {
		t.Fatal("signed instants or tie break incorrect")
	}
	m.ID = vault.RandomID()
	m.Sender = other.Self.ID
	m.SignFP = other.Self.SignFP
	m.Identity = other.Bundle
	m.Created = "2026-11-20T00:00:00Z"
	_, err = bob.Receive(makePacket(m, other))
	must(t, err)
	m.Sender = alice.Self.ID
	m.SignFP = alice.Self.SignFP
	m.Identity = alice.Bundle
	m.ID = vault.RandomID()
	m.Created = "2026-01-01T00:00:00Z"
	_, err = bob.Receive(makePacket(m, alice))
	must(t, err)
	list, err := bob.Contacts()
	must(t, err)
	if len(list) != 2 || list[0].ID != other.Self.ID || list[1].ID != alice.Self.ID {
		t.Fatal("historical import reordered sidebar or conflated display names")
	}
	d, err := bob.Draft(other.Self.ID)
	must(t, err)
	if d.Text != "existing draft" {
		t.Fatal("wrong conversation draft changed")
	}
	m.ID = firstID
	m.Recipient = other.Self.ID
	if _, err = bob.Receive(makePacket(m, alice)); err == nil {
		t.Fatal("accepted readdressed signed content")
	}
	i, _, err := InspectIdentity(other.Bundle)
	must(t, err)
	i.ID = alice.Self.ID
	raw, err := json.Marshal(i)
	must(t, err)
	bundle, err := pq.Sign(other.keys.SignCert, other.keys.SignKey, raw)
	must(t, err)
	if err = bob.Accept(bundle); err == nil {
		t.Fatal("accepted changed public keys")
	}
	pin, stored, err := bob.contact(alice.Self.ID)
	must(t, err)
	if pin.Trust != "Key changed" || !bytes.Equal(stored, alice.Bundle) {
		t.Fatal("changed identity replaced pin")
	}
}
