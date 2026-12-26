package voice

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
)

// Nobody's memory is given to another, and what is remembered goes to whom it
// is of.
func TestHistoryByMember(t *testing.T) {
	mum, dad := uuid.New(), uuid.New()
	h := newHistory(MemoryKey{})
	h.recalled = map[uuid.UUID]bool{uuid.Nil: true, mum: true, dad: true}
	h.summaries = map[uuid.UUID]string{uuid.Nil: "house", mum: "mum's", dad: "dad's"}
	h.turns = []Exchange{{User: "old mum", Owner: mum, Private: true}, {User: "unsure", Member: dad}}
	h.add(Exchange{User: "dad now", Member: dad, Owner: dad})
	h.add(Exchange{User: "guest"})

	said := func(e []Exchange) (out []string) {
		for _, x := range e {
			out = append(out, x.User)
		}
		return out
	}
	all, own, turns := h.snapshot(uuid.Nil)
	require.Equal(t, []string{"house", ""}, []string{all, own})
	require.Equal(t, []string{"unsure", "dad now", "guest"}, said(turns))
	_, own, turns = h.snapshot(dad)
	require.Equal(t, "dad's", own)
	require.NotContains(t, said(turns), "old mum")
	_, own, turns = h.snapshot(mum)
	require.Equal(t, "mum's", own)
	require.Contains(t, said(turns), "old mum")

	got := map[uuid.UUID][]string{}
	require.NoError(t, h.fold(1, func(_ string, turns []Exchange, member uuid.UUID) (string, error) {
		got[member] = said(turns)
		return "new", nil
	}, func(uuid.UUID, string) {}))
	require.Equal(t, map[uuid.UUID][]string{mum: {"old mum"}, dad: {"dad now"}, uuid.Nil: {"unsure", "guest"}}, got)

	h.turns = []Exchange{{User: "dad again", Owner: dad}, {User: "guest"}}
	h.forget([]speaker.Member{{ID: mum}})
	_, own, turns = h.snapshot(dad)
	require.Empty(t, own)
	require.Equal(t, []string{"guest"}, said(turns))
}

// Only somebody surely heard is reminded of anything, or remembered.
func TestOnlySureVoicesHaveAMemory(t *testing.T) {
	r := speaker.Result{Status: speaker.Identified, Member: speaker.Member{ID: uuid.New(), Role: speaker.Child}}
	require.Equal(t, uuid.Nil, person{Result: r}.recalls())
	r.Sure = true
	require.Equal(t, r.Member.ID, person{Result: r}.recalls())
}
