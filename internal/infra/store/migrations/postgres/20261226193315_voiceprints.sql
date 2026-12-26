-- Modify "chat_messages" table
ALTER TABLE "chat_messages" ADD COLUMN "speaker_member_id" uuid NULL, ADD COLUMN "speaker_name" character varying NOT NULL DEFAULT '', ADD COLUMN "speaker_sure" boolean NOT NULL DEFAULT false;
-- Create index "chat_messages_speaker" to table: "chat_messages"
CREATE INDEX "chat_messages_speaker" ON "chat_messages" ("tenant_id", "speaker_member_id") WHERE (speaker_member_id IS NOT NULL);
-- Modify "voice_device_settings" table
ALTER TABLE "voice_device_settings" ADD COLUMN "voice_lock" character varying NOT NULL DEFAULT 'off';
-- Modify "family_members" table
ALTER TABLE "family_members" ADD COLUMN "voice_revision" bigint NOT NULL DEFAULT 0;
-- Create "chat_memories" table
CREATE TABLE "chat_memories" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "summary" text NOT NULL DEFAULT '', "tenant_id" uuid NOT NULL, "session_id" uuid NOT NULL, "member_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "chat_memories_chat_sessions_session" FOREIGN KEY ("tenant_id", "session_id") REFERENCES "chat_sessions" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "chat_memories_family_members_member" FOREIGN KEY ("tenant_id", "member_id") REFERENCES "family_members" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "chat_memories_tenants_tenant" FOREIGN KEY ("tenant_id") REFERENCES "tenants" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "chatmemory_member_id" to table: "chat_memories"
CREATE INDEX "chatmemory_member_id" ON "chat_memories" ("member_id");
-- Create index "chatmemory_session_id_member_id" to table: "chat_memories"
CREATE UNIQUE INDEX "chatmemory_session_id_member_id" ON "chat_memories" ("session_id", "member_id");
-- Create index "chatmemory_tenant_id_id" to table: "chat_memories"
CREATE UNIQUE INDEX "chatmemory_tenant_id_id" ON "chat_memories" ("tenant_id", "id");
-- Create "voiceprints" table
CREATE TABLE "voiceprints" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "model" character varying NOT NULL, "enrolled" bytea NOT NULL, "vector" bytea NOT NULL, "observed" bytea NULL, "sample_count" bigint NOT NULL DEFAULT 0, "consented_at" timestamptz NOT NULL, "tenant_id" uuid NOT NULL, "member_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "voiceprints_family_members_member" FOREIGN KEY ("tenant_id", "member_id") REFERENCES "family_members" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "voiceprints_tenants_tenant" FOREIGN KEY ("tenant_id") REFERENCES "tenants" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "voiceprint_member_id" to table: "voiceprints"
CREATE UNIQUE INDEX "voiceprint_member_id" ON "voiceprints" ("member_id");
-- Create index "voiceprint_tenant_id_id" to table: "voiceprints"
CREATE UNIQUE INDEX "voiceprint_tenant_id_id" ON "voiceprints" ("tenant_id", "id");
