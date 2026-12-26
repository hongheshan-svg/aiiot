package api_test

import (
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// voiceSlotScenario is how the slots of a vendor that clones into them are
// entered and counted.
func voiceSlotScenario(t *testing.T, s *store.Store) {
	w := newConsoleWith(t, s, credentialOptions())
	account(t, w.e, uuid.Nil, "root", iam.PlatformAdmin)
	root, _ := signIn(t, w.e, "root")
	create := func(prefix, name string, settings body) string {
		who := w.boss
		if prefix != "" {
			who = root
		}
		return prefix + "/provider-credentials/" + expect(t, who.do("POST", prefix+"/provider-credentials",
			body{"kind": "tts", "provider": "fake", "name": name, "config": settings}), 201, "").String("id") + "/voice-slots"
	}
	for _, prefix := range []string{"", "/platform"} {
		who := w.boss
		if prefix != "" {
			who = root
		}
		own := create(prefix, "slots", body{"clone_slots": true})
		other := create(prefix, "other", body{"clone_slots": true})
		plain := create(prefix, "plain", body{"clone_account": "no-slots" + prefix})

		r := expect(t, who.do("GET", own, nil), 200, "")
		require.Equal(t, true, r.JSON["supported"])
		require.Empty(t, r.JSON["speaker_ids"])
		ids := body{"speaker_ids": []string{"S_one" + prefix[min(len(prefix), 1):], "S_two" + prefix[min(len(prefix), 1):]}}
		r = expect(t, who.do("PUT", own, ids), 200, "")
		require.EqualValues(t, 2, r.JSON["total"])
		require.EqualValues(t, 2, r.JSON["free"])
		expect(t, who.do("PUT", other, ids), 409, "credential.voice_slot_taken")
		expect(t, who.do("PUT", own, body{"speaker_ids": []string{"a b"}}), 422, "request.validation_failed")
		expect(t, who.do("PUT", plain, ids), 409, "credential.no_voice_slots")
		require.Equal(t, false, expect(t, who.do("GET", plain, nil), 200, "").JSON["supported"])
		// An id the vendor does not know is refused with the very same answer,
		// and the attempt is on record.
		strict := create(prefix, "strict", body{"clone_slots": true, "clone_account": "strict" + prefix, "clone_unknown": []string{"S_ghost"}})
		expect(t, who.do("PUT", strict, body{"speaker_ids": []string{"S_ghost"}}), 409, "credential.voice_slot_taken")
		bg := tenancy.Bypass(w.f.ctx, tenancy.Background)
		require.Positive(t, w.e.Store.Client(bg).AuditLog.Query().
			Where(auditlog.Action("credential.voice_slot_refused"), auditlog.TargetType("provider_credential")).CountX(bg))
		// Deleting the set-up frees the ids for another.
		expect(t, who.do("DELETE", own[:len(own)-len("/voice-slots")], nil), 204, "")
		expect(t, who.do("GET", own, nil), 404, "credential.not_found")
		expect(t, who.do("PUT", own, ids), 404, "credential.not_found")
		expect(t, who.do("PUT", other, ids), 200, "")
	}
	require.NotZero(t, w.e.Store.Client(w.f.ctx).ProviderCredential.Query().
		Where(providercredential.TenantIDNotNil()).CountX(w.f.ctx))
}

func TestVoiceSlots(t *testing.T) {
	parallel(t)
	storetest.Each(t, voiceSlotScenario)
}
