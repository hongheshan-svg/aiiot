-- Disable the enforcement of foreign-keys constraints
PRAGMA foreign_keys = off;
-- Create "new_brands" table
CREATE TABLE `new_brands` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `app_key` text NOT NULL, `name` text NOT NULL, `logo_url` text NOT NULL DEFAULT (''), `primary_color` text NOT NULL DEFAULT (''), `secondary_color` text NOT NULL DEFAULT (''), `dark_mode` text NOT NULL DEFAULT ('system'), `activation_message` text NOT NULL DEFAULT (''), `support_url` text NOT NULL DEFAULT (''), `privacy_url` text NOT NULL DEFAULT (''), `terms_url` text NOT NULL DEFAULT (''), `custom_domain` text NULL, `features` json NOT NULL, `default_locale` text NOT NULL DEFAULT ('zh-CN'), `supported_locales` json NOT NULL, `localized` json NOT NULL, `phone_country_codes` json NOT NULL, `login_methods` json NOT NULL, `regions` json NOT NULL, `terms_version` text NOT NULL DEFAULT (''), `voice_clone_limit` integer NOT NULL DEFAULT (3), `tenant_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `brands_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Copy rows from old table "brands" to new temporary table "new_brands"
INSERT INTO `new_brands` (`id`, `created_at`, `updated_at`, `app_key`, `name`, `logo_url`, `primary_color`, `secondary_color`, `dark_mode`, `activation_message`, `support_url`, `privacy_url`, `terms_url`, `custom_domain`, `features`, `default_locale`, `supported_locales`, `localized`, `phone_country_codes`, `login_methods`, `regions`, `terms_version`, `tenant_id`) SELECT `id`, `created_at`, `updated_at`, `app_key`, `name`, `logo_url`, `primary_color`, `secondary_color`, `dark_mode`, `activation_message`, `support_url`, `privacy_url`, `terms_url`, `custom_domain`, `features`, `default_locale`, `supported_locales`, `localized`, `phone_country_codes`, `login_methods`, `regions`, `terms_version`, `tenant_id` FROM `brands`;
-- Drop "brands" table after copying rows
DROP TABLE `brands`;
-- Rename temporary table "new_brands" to "brands"
ALTER TABLE `new_brands` RENAME TO `brands`;
-- Create index "brands_app_key_key" to table: "brands"
CREATE UNIQUE INDEX `brands_app_key_key` ON `brands` (`app_key`);
-- Create index "brands_custom_domain_key" to table: "brands"
CREATE UNIQUE INDEX `brands_custom_domain_key` ON `brands` (`custom_domain`);
-- Create index "brand_tenant_id_id" to table: "brands"
CREATE UNIQUE INDEX `brand_tenant_id_id` ON `brands` (`tenant_id`, `id`);
-- Create "new_voices" table
CREATE TABLE `new_voices` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `provider` text NOT NULL, `provider_voice_id` text NOT NULL, `name` text NOT NULL, `gender` text NOT NULL DEFAULT ('neutral'), `language` text NOT NULL, `sample_url` text NOT NULL DEFAULT (''), `tags` json NOT NULL, `enabled` bool NOT NULL DEFAULT (true), `kind` text NOT NULL DEFAULT ('preset'), `status` text NOT NULL DEFAULT ('ready'), `failure_code` text NOT NULL DEFAULT (''), `sample_key` text NOT NULL DEFAULT (''), `consented_at` datetime NULL, `credential_id` uuid NULL, `recording_key` text NOT NULL DEFAULT (''), `request_key` text NOT NULL DEFAULT (''), `submitted_at` datetime NULL, `trainings_before` integer NULL, `filler_keys` json NULL, `filler_due` datetime NULL, `filler_tries` integer NOT NULL DEFAULT (0), `lease_until` datetime NULL, `tenant_id` uuid NOT NULL, `owner_user_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `voices_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `voices_end_users_owner` FOREIGN KEY (`tenant_id`, `owner_user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `voices_cloned_owned` CHECK ((kind = 'cloned') = (owner_user_id IS NOT NULL)));
-- Copy rows from old table "voices" to new temporary table "new_voices"
INSERT INTO `new_voices` (`id`, `created_at`, `updated_at`, `provider`, `provider_voice_id`, `name`, `gender`, `language`, `sample_url`, `tags`, `enabled`, `kind`, `status`, `failure_code`, `sample_key`, `consented_at`, `tenant_id`, `owner_user_id`) SELECT `id`, `created_at`, `updated_at`, `provider`, `provider_voice_id`, `name`, `gender`, `language`, `sample_url`, `tags`, `enabled`, `kind`, `status`, `failure_code`, `sample_key`, `consented_at`, `tenant_id`, `owner_user_id` FROM `voices`;
-- Drop "voices" table after copying rows
DROP TABLE `voices`;
-- Rename temporary table "new_voices" to "voices"
ALTER TABLE `new_voices` RENAME TO `voices`;
-- Create index "voice_tenant_id_id" to table: "voices"
CREATE UNIQUE INDEX `voice_tenant_id_id` ON `voices` (`tenant_id`, `id`);
-- Create index "voice_tenant_id_provider_provider_voice_id" to table: "voices"
CREATE UNIQUE INDEX `voice_tenant_id_provider_provider_voice_id` ON `voices` (`tenant_id`, `provider`, `provider_voice_id`);
-- Create index "voice_tenant_id_owner_user_id_id" to table: "voices"
CREATE INDEX `voice_tenant_id_owner_user_id_id` ON `voices` (`tenant_id`, `owner_user_id`, `id`);
-- Create index "voice_status_lease_until" to table: "voices"
CREATE INDEX `voice_status_lease_until` ON `voices` (`status`, `lease_until`);
-- Create index "voice_filler_due" to table: "voices"
CREATE INDEX `voice_filler_due` ON `voices` (`filler_due`);
-- Create "voice_slots" table
CREATE TABLE `voice_slots` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `credential_id` uuid NOT NULL, `provider` text NOT NULL, `speaker_id` text NOT NULL, `state` text NOT NULL DEFAULT ('free'), `voice_id` uuid NULL, `listed` bool NOT NULL DEFAULT (true), `removed` bool NOT NULL DEFAULT (false), `unusable` bool NOT NULL DEFAULT (false), `trained` bool NOT NULL DEFAULT (false), `trainings_left` integer NOT NULL DEFAULT (-1), `overwrite_before` integer NULL, `release_at` datetime NULL, `free_after` datetime NULL, `attempts` integer NOT NULL DEFAULT (0), `tenant_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `voice_slots_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "voiceslot_tenant_id_id" to table: "voice_slots"
CREATE UNIQUE INDEX `voiceslot_tenant_id_id` ON `voice_slots` (`tenant_id`, `id`);
-- Create index "voiceslot_provider_speaker_id" to table: "voice_slots"
CREATE UNIQUE INDEX `voiceslot_provider_speaker_id` ON `voice_slots` (`provider`, `speaker_id`);
-- Create index "voiceslot_credential_id" to table: "voice_slots"
CREATE INDEX `voiceslot_credential_id` ON `voice_slots` (`credential_id`);
-- Create index "voiceslot_state_release_at" to table: "voice_slots"
CREATE INDEX `voiceslot_state_release_at` ON `voice_slots` (`state`, `release_at`);
-- Create index "voiceslot_voice_id" to table: "voice_slots"
CREATE INDEX `voiceslot_voice_id` ON `voice_slots` (`voice_id`);
-- Enable back the enforcement of foreign-keys constraints
PRAGMA foreign_keys = on;
