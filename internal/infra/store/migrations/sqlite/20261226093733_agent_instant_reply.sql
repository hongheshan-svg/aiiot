-- Disable the enforcement of foreign-keys constraints
PRAGMA foreign_keys = off;
-- Create "new_agents" table
CREATE TABLE `new_agents` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `name` text NOT NULL, `avatar_url` text NOT NULL DEFAULT (''), `description` text NOT NULL DEFAULT (''), `persona_prompt` text NOT NULL DEFAULT (''), `greeting` text NOT NULL DEFAULT (''), `wake_reply` bool NOT NULL DEFAULT (true), `instant_reply` bool NOT NULL DEFAULT (true), `language` text NOT NULL DEFAULT (''), `memory_enabled` bool NOT NULL DEFAULT (true), `is_template` bool NOT NULL DEFAULT (false), `tenant_id` uuid NOT NULL, `owner_user_id` uuid NULL, `voice_id` uuid NULL, `llm_profile_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `agents_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `agents_end_users_owner` FOREIGN KEY (`tenant_id`, `owner_user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `agents_voices_voice` FOREIGN KEY (`tenant_id`, `voice_id`) REFERENCES `voices` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `agents_provider_credentials_llm_profile` FOREIGN KEY (`tenant_id`, `llm_profile_id`) REFERENCES `provider_credentials` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `agents_template_or_owned` CHECK (is_template = (owner_user_id IS NULL)));
-- Copy rows from old table "agents" to new temporary table "new_agents"
INSERT INTO `new_agents` (`id`, `created_at`, `updated_at`, `name`, `avatar_url`, `description`, `persona_prompt`, `greeting`, `wake_reply`, `language`, `memory_enabled`, `is_template`, `tenant_id`, `owner_user_id`, `voice_id`, `llm_profile_id`) SELECT `id`, `created_at`, `updated_at`, `name`, `avatar_url`, `description`, `persona_prompt`, `greeting`, `wake_reply`, `language`, `memory_enabled`, `is_template`, `tenant_id`, `owner_user_id`, `voice_id`, `llm_profile_id` FROM `agents`;
-- Drop "agents" table after copying rows
DROP TABLE `agents`;
-- Rename temporary table "new_agents" to "agents"
ALTER TABLE `new_agents` RENAME TO `agents`;
-- Create index "agent_tenant_id_id" to table: "agents"
CREATE UNIQUE INDEX `agent_tenant_id_id` ON `agents` (`tenant_id`, `id`);
-- Create index "agent_tenant_id_owner_user_id_id" to table: "agents"
CREATE INDEX `agent_tenant_id_owner_user_id_id` ON `agents` (`tenant_id`, `owner_user_id`, `id`);
-- Create index "agent_voice_id" to table: "agents"
CREATE INDEX `agent_voice_id` ON `agents` (`voice_id`);
-- Create index "agent_llm_profile_id" to table: "agents"
CREATE INDEX `agent_llm_profile_id` ON `agents` (`llm_profile_id`);
-- Enable back the enforcement of foreign-keys constraints
PRAGMA foreign_keys = on;
