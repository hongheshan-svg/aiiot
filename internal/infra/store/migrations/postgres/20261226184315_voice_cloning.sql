-- Modify "brands" table
ALTER TABLE "brands" ADD COLUMN "voice_clone_limit" bigint NOT NULL DEFAULT 3;
-- Modify "voices" table
ALTER TABLE "voices" ADD COLUMN "credential_id" uuid NULL, ADD COLUMN "recording_key" character varying NOT NULL DEFAULT '', ADD COLUMN "request_key" character varying NOT NULL DEFAULT '', ADD COLUMN "submitted_at" timestamptz NULL, ADD COLUMN "trainings_before" bigint NULL, ADD COLUMN "filler_keys" jsonb NULL, ADD COLUMN "filler_due" timestamptz NULL, ADD COLUMN "filler_tries" bigint NOT NULL DEFAULT 0, ADD COLUMN "lease_until" timestamptz NULL;
-- Create index "voice_filler_due" to table: "voices"
CREATE INDEX "voice_filler_due" ON "voices" ("filler_due");
-- Create index "voice_status_lease_until" to table: "voices"
CREATE INDEX "voice_status_lease_until" ON "voices" ("status", "lease_until");
-- Create "voice_slots" table
CREATE TABLE "voice_slots" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "credential_id" uuid NOT NULL, "provider" character varying NOT NULL, "speaker_id" character varying NOT NULL, "state" character varying NOT NULL DEFAULT 'free', "voice_id" uuid NULL, "listed" boolean NOT NULL DEFAULT true, "removed" boolean NOT NULL DEFAULT false, "unusable" boolean NOT NULL DEFAULT false, "trained" boolean NOT NULL DEFAULT false, "trainings_left" bigint NOT NULL DEFAULT -1, "overwrite_before" bigint NULL, "release_at" timestamptz NULL, "free_after" timestamptz NULL, "attempts" bigint NOT NULL DEFAULT 0, "tenant_id" uuid NULL, PRIMARY KEY ("id"), CONSTRAINT "voice_slots_tenants_tenant" FOREIGN KEY ("tenant_id") REFERENCES "tenants" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "voiceslot_credential_id" to table: "voice_slots"
CREATE INDEX "voiceslot_credential_id" ON "voice_slots" ("credential_id");
-- Create index "voiceslot_provider_speaker_id" to table: "voice_slots"
CREATE UNIQUE INDEX "voiceslot_provider_speaker_id" ON "voice_slots" ("provider", "speaker_id");
-- Create index "voiceslot_state_release_at" to table: "voice_slots"
CREATE INDEX "voiceslot_state_release_at" ON "voice_slots" ("state", "release_at");
-- Create index "voiceslot_tenant_id_id" to table: "voice_slots"
CREATE UNIQUE INDEX "voiceslot_tenant_id_id" ON "voice_slots" ("tenant_id", "id");
-- Create index "voiceslot_voice_id" to table: "voice_slots"
CREATE INDEX "voiceslot_voice_id" ON "voice_slots" ("voice_id");
