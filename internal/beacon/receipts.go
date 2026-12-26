package beacon

import (
	"encoding/hex"
	"errors"
	"time"
)

// A receipt cannot start a download. It never contains a title, client URL,
// descriptor, tracker passkey or source path. Reattachment is an explicit,
// authenticated submission with a new stability period.
const receiptKey = "protection/receipts"

type receipt struct {
	Kind, Token, Client string
	Bytes               uint64
	At                  time.Time
}

func validDigest(s string) bool {
	_, e := hex.DecodeString(s)
	return len(s) == 64 && e == nil
}
func (g *controller) loadReceipts(s *State) error {
	if err := s.get(receiptKey, &g.receipts); err != nil || len(g.receipts) > 32 {
		return noSnapshot
	}
	seen := map[string]bool{}
	for _, r := range g.receipts {
		if r.Kind != "qb" && r.Kind != "sab" || !validDigest(r.Token) || !validDigest(r.Client) || r.Bytes == 0 || seen[r.Token] || r.At.IsZero() {
			return noSnapshot
		}
		seen[r.Token] = true
	}
	return nil
}
func (g *controller) withoutReceipt(token string) ([]receipt, bool) {
	for i, r := range g.receipts {
		if r.Token == token {
			return append(g.receipts[:i:i], g.receipts[i+1:]...), true
		}
	}
	return g.receipts, false
}
func (a *App) remember(f *submission, previous string) error {
	g := a.guard
	for _, l := range a.allLinks() {
		if l.p.Kind == f.Kind && l.saved != f.Client {
			return notReady
		}
	}
	if previous != "" && previous != f.Token {
		return errors.New("Select the original file for this waiting item.")
	}
	for _, r := range g.receipts {
		if r.Token != f.Token {
			continue
		}
		if r.Client != f.Client || r.Kind != f.Kind || r.Bytes != f.Bytes {
			return errors.New("The connection or estimate changed. Review the client and forget this receipt first.")
		}
		return nil
	}
	if previous != "" {
		return notReady
	}
	if len(g.receipts) >= 32 {
		return errors.New("Queue full. Review the 32 waiting items, including any that need files.")
	}
	items := append(g.receipts, receipt{Kind: f.Kind, Token: f.Token, Client: f.Client, Bytes: f.Bytes, At: a.now().UTC()})
	if a.state.save(receiptKey, items) != nil {
		return noSnapshot
	}
	g.receipts = items
	return nil
}

// Remove the receipt and persist the pending intent in the same commit.
// A crash at any later point cannot expose this work for accidental replay.
func (s *State) saveCommand(history []actionEntry, items []receipt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.attached() {
		return noSnapshot
	}
	tx, e := s.db.Begin()
	if e == nil {
		defer tx.Rollback()
		e = put(tx, journalKey, history)
		if e == nil && history[0].Action == "Submit" {
			e = put(tx, receiptKey, items)
		}
		if e == nil {
			e = tx.Commit()
		}
	}
	if e != nil {
		s.degraded = true
	}
	return e
}

func (g *controller) appendReceipts(x *protectionInfo) {
	active := map[string]bool{}
	for _, w := range g.waiting {
		active[w.Token] = true
	}
	for _, r := range g.receipts {
		if active[r.Token] {
			continue
		}
		x.Rows = append(x.Rows, protectionRow{Token: r.Token, Kind: r.Kind, Name: "Waiting item · " + r.Token[:10],
			Need: r.Bytes, Status: "Queued " + r.At.UTC().Format("02 Jan 15:04 UTC"), Decision: "Needs file", Detached: true,
			Reason: "No download will start. Check the client first, then enable Auto queue and reattach the original file, or forget this item."})
	}
}
