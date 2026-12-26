-- Disable the enforcement of foreign-keys constraints
PRAGMA foreign_keys = off;
-- Create "new_chat_messages" table
CREATE TABLE `new_chat_messages` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `role` text NOT NULL, `text` text NOT NULL DEFAULT (''), `audio_key` text NULL, `speaker_member_id` uuid NULL, `speaker_name` text NOT NULL DEFAULT (''), `emotion` text NOT NULL DEFAULT (''), `tool_name` text NOT NULL DEFAULT (''), `latency_ms` json NULL, `tenant_id` uuid NOT NULL, `session_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `chat_messages_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `chat_messages_chat_sessions_messages` FOREIGN KEY (`tenant_id`, `session_id`) REFERENCES `chat_sessions` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Copy rows from old table "chat_messages" to new temporary table "new_chat_messages"
INSERT INTO `new_chat_messages` (`id`, `created_at`, `updated_at`, `role`, `text`, `audio_key`, `emotion`, `tool_name`, `latency_ms`, `tenant_id`, `session_id`) SELECT `id`, `created_at`, `updated_at`, `role`, `text`, `audio_key`, `emotion`, `tool_name`, `latency_ms`, `tenant_id`, `session_id` FROM `chat_messages`;
-- Drop "chat_messages" table after copying rows
DROP TABLE `chat_messages`;
-- Rename temporary table "new_chat_messages" to "chat_messages"
ALTER TABLE `new_chat_messages` RENAME TO `chat_messages`;
-- Create index "chatmessage_tenant_id_id" to table: "chat_messages"
CREATE UNIQUE INDEX `chatmessage_tenant_id_id` ON `chat_messages` (`tenant_id`, `id`);
-- Create index "chatmessage_tenant_id_session_id_id" to table: "chat_messages"
CREATE INDEX `chatmessage_tenant_id_session_id_id` ON `chat_messages` (`tenant_id`, `session_id`, `id`);
-- Create index "chat_messages_speaker" to table: "chat_messages"
CREATE INDEX `chat_messages_speaker` ON `chat_messages` (`tenant_id`, `speaker_member_id`) WHERE speaker_member_id IS NOT NULL;
-- Create "new_voice_device_settings" table
CREATE TABLE `new_voice_device_settings` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `wake_sensitivity` text NULL, `voice_lock` text NOT NULL DEFAULT ('off'), `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, `agent_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `voice_device_settings_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `voice_device_settings_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `voice_device_settings_agents_agent` FOREIGN KEY (`tenant_id`, `agent_id`) REFERENCES `agents` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Copy rows from old table "voice_device_settings" to new temporary table "new_voice_device_settings"
INSERT INTO `new_voice_device_settings` (`id`, `created_at`, `updated_at`, `wake_sensitivity`, `tenant_id`, `device_id`, `agent_id`) SELECT `id`, `created_at`, `updated_at`, `wake_sensitivity`, `tenant_id`, `device_id`, `agent_id` FROM `voice_device_settings`;
-- Drop "voice_device_settings" table after copying rows
DROP TABLE `voice_device_settings`;
-- Rename temporary table "new_voice_device_settings" to "voice_device_settings"
ALTER TABLE `new_voice_device_settings` RENAME TO `voice_device_settings`;
-- Create index "voicedevicesetting_tenant_id_id" to table: "voice_device_settings"
CREATE UNIQUE INDEX `voicedevicesetting_tenant_id_id` ON `voice_device_settings` (`tenant_id`, `id`);
-- Create index "voicedevicesetting_device_id" to table: "voice_device_settings"
CREATE UNIQUE INDEX `voicedevicesetting_device_id` ON `voice_device_settings` (`device_id`);
-- Create index "voicedevicesetting_agent_id" to table: "voice_device_settings"
CREATE INDEX `voicedevicesetting_agent_id` ON `voice_device_settings` (`agent_id`);
-- Create "voiceprints" table
CREATE TABLE `voiceprints` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `model` text NOT NULL, `enrolled` blob NOT NULL, `vector` blob NOT NULL, `observed` blob NULL, `sample_count` integer NOT NULL DEFAULT (0), `consented_at` datetime NOT NULL, `tenant_id` uuid NOT NULL, `member_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `voiceprints_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `voiceprints_family_members_member` FOREIGN KEY (`tenant_id`, `member_id`) REFERENCES `family_members` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "voiceprint_tenant_id_id" to table: "voiceprints"
CREATE UNIQUE INDEX `voiceprint_tenant_id_id` ON `voiceprints` (`tenant_id`, `id`);
-- Create index "voiceprint_member_id" to table: "voiceprints"
CREATE UNIQUE INDEX `voiceprint_member_id` ON `voiceprints` (`member_id`);
-- Enable back the enforcement of foreign-keys constraints
PRAGMA foreign_keys = on;
