-- Create "activation_codes" table
CREATE TABLE `activation_codes` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `code` text NOT NULL, `challenge` text NOT NULL DEFAULT (''), `expires_at` datetime NOT NULL, `used_at` datetime NULL, `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, `used_by` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `activation_codes_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `activation_codes_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `activation_codes_end_users_used_by_user` FOREIGN KEY (`tenant_id`, `used_by`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "activationcode_tenant_id_id" to table: "activation_codes"
CREATE UNIQUE INDEX `activationcode_tenant_id_id` ON `activation_codes` (`tenant_id`, `id`);
-- Create index "activationcode_live_code" to table: "activation_codes"
CREATE UNIQUE INDEX `activationcode_live_code` ON `activation_codes` (`tenant_id`, `code`) WHERE used_at IS NULL;
-- Create index "activationcode_live_device" to table: "activation_codes"
CREATE UNIQUE INDEX `activationcode_live_device` ON `activation_codes` (`device_id`) WHERE used_at IS NULL;
-- Create index "activationcode_device_id" to table: "activation_codes"
CREATE INDEX `activationcode_device_id` ON `activation_codes` (`device_id`);
-- Create index "activationcode_used_by" to table: "activation_codes"
CREATE INDEX `activationcode_used_by` ON `activation_codes` (`used_by`);
-- Create index "activationcode_expires_at" to table: "activation_codes"
CREATE INDEX `activationcode_expires_at` ON `activation_codes` (`expires_at`);
-- Create "admin_refresh_tokens" table
CREATE TABLE `admin_refresh_tokens` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `token_hash` text NOT NULL, `family_id` uuid NOT NULL, `expires_at` datetime NOT NULL, `used_at` datetime NULL, `revoked_at` datetime NULL, `ip` text NOT NULL DEFAULT (''), `user_agent` text NOT NULL DEFAULT (''), `tenant_id` uuid NULL, `admin_user_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `admin_refresh_tokens_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `admin_refresh_tokens_admin_users_admin_user` FOREIGN KEY (`admin_user_id`) REFERENCES `admin_users` (`id`) ON DELETE CASCADE, CONSTRAINT `admin_refresh_tokens_admin_users_admin_user_tenant` FOREIGN KEY (`tenant_id`, `admin_user_id`) REFERENCES `admin_users` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "admin_refresh_tokens_token_hash_key" to table: "admin_refresh_tokens"
CREATE UNIQUE INDEX `admin_refresh_tokens_token_hash_key` ON `admin_refresh_tokens` (`token_hash`);
-- Create index "adminrefreshtoken_tenant_id_id" to table: "admin_refresh_tokens"
CREATE UNIQUE INDEX `adminrefreshtoken_tenant_id_id` ON `admin_refresh_tokens` (`tenant_id`, `id`);
-- Create index "adminrefreshtoken_admin_user_id" to table: "admin_refresh_tokens"
CREATE INDEX `adminrefreshtoken_admin_user_id` ON `admin_refresh_tokens` (`admin_user_id`);
-- Create index "adminrefreshtoken_family_id" to table: "admin_refresh_tokens"
CREATE INDEX `adminrefreshtoken_family_id` ON `admin_refresh_tokens` (`family_id`);
-- Create index "adminrefreshtoken_expires_at" to table: "admin_refresh_tokens"
CREATE INDEX `adminrefreshtoken_expires_at` ON `admin_refresh_tokens` (`expires_at`);
-- Create "admin_users" table
CREATE TABLE `admin_users` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `username` text NOT NULL, `email` text NULL, `password_hash` text NOT NULL, `role` text NOT NULL, `status` text NOT NULL DEFAULT ('active'), `locale` text NOT NULL DEFAULT (''), `last_login_at` datetime NULL, `grants` json NOT NULL, `tenant_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `admin_users_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `admin_users_platform_role` CHECK ((role = 'platform_admin') = (tenant_id IS NULL)));
-- Create index "admin_users_username_key" to table: "admin_users"
CREATE UNIQUE INDEX `admin_users_username_key` ON `admin_users` (`username`);
-- Create index "admin_users_email_key" to table: "admin_users"
CREATE UNIQUE INDEX `admin_users_email_key` ON `admin_users` (`email`);
-- Create index "adminuser_tenant_id_id" to table: "admin_users"
CREATE UNIQUE INDEX `adminuser_tenant_id_id` ON `admin_users` (`tenant_id`, `id`);
-- Create "agents" table
CREATE TABLE `agents` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `name` text NOT NULL, `avatar_url` text NOT NULL DEFAULT (''), `description` text NOT NULL DEFAULT (''), `persona_prompt` text NOT NULL DEFAULT (''), `greeting` text NOT NULL DEFAULT (''), `wake_reply` bool NOT NULL DEFAULT (true), `language` text NOT NULL DEFAULT (''), `memory_enabled` bool NOT NULL DEFAULT (true), `is_template` bool NOT NULL DEFAULT (false), `tenant_id` uuid NOT NULL, `owner_user_id` uuid NULL, `voice_id` uuid NULL, `llm_profile_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `agents_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `agents_end_users_owner` FOREIGN KEY (`tenant_id`, `owner_user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `agents_voices_voice` FOREIGN KEY (`tenant_id`, `voice_id`) REFERENCES `voices` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `agents_provider_credentials_llm_profile` FOREIGN KEY (`tenant_id`, `llm_profile_id`) REFERENCES `provider_credentials` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `agents_template_or_owned` CHECK (is_template = (owner_user_id IS NULL)));
-- Create index "agent_tenant_id_id" to table: "agents"
CREATE UNIQUE INDEX `agent_tenant_id_id` ON `agents` (`tenant_id`, `id`);
-- Create index "agent_tenant_id_owner_user_id_id" to table: "agents"
CREATE INDEX `agent_tenant_id_owner_user_id_id` ON `agents` (`tenant_id`, `owner_user_id`, `id`);
-- Create index "agent_voice_id" to table: "agents"
CREATE INDEX `agent_voice_id` ON `agents` (`voice_id`);
-- Create index "agent_llm_profile_id" to table: "agents"
CREATE INDEX `agent_llm_profile_id` ON `agents` (`llm_profile_id`);
-- Create "alarms" table
CREATE TABLE `alarms` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `property` text NOT NULL, `severity` text NOT NULL, `active` bool NOT NULL DEFAULT (true), `first_at` datetime NOT NULL, `raised_at` datetime NOT NULL, `last_at` datetime NOT NULL, `count` integer NOT NULL DEFAULT (1), `value` real NOT NULL, `cleared_at` datetime NULL, `acknowledged_at` datetime NULL, `acknowledged_by` text NOT NULL DEFAULT (''), `tenant_id` uuid NOT NULL, `rule_id` uuid NULL, `device_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `alarms_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `alarms_alarm_rules_rule` FOREIGN KEY (`tenant_id`, `rule_id`) REFERENCES `alarm_rules` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `alarms_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "alarm_tenant_id_id" to table: "alarms"
CREATE UNIQUE INDEX `alarm_tenant_id_id` ON `alarms` (`tenant_id`, `id`);
-- Create index "alarm_one_active" to table: "alarms"
CREATE UNIQUE INDEX `alarm_one_active` ON `alarms` (`rule_id`, `device_id`, `property`) WHERE active;
-- Create index "alarm_rule_id" to table: "alarms"
CREATE INDEX `alarm_rule_id` ON `alarms` (`rule_id`);
-- Create index "alarm_device_id" to table: "alarms"
CREATE INDEX `alarm_device_id` ON `alarms` (`device_id`);
-- Create index "alarm_tenant_id_active_id" to table: "alarms"
CREATE INDEX `alarm_tenant_id_active_id` ON `alarms` (`tenant_id`, `active`, `id`);
-- Create index "alarm_active_device" to table: "alarms"
CREATE INDEX `alarm_active_device` ON `alarms` (`tenant_id`, `device_id`) WHERE active;
-- Create "alarm_rules" table
CREATE TABLE `alarm_rules` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `property` text NOT NULL, `comparison` text NOT NULL, `threshold` real NOT NULL, `clear_threshold` real NOT NULL, `severity` text NOT NULL DEFAULT ('warning'), `enabled` bool NOT NULL DEFAULT (true), `tenant_id` uuid NOT NULL, `product_id` uuid NOT NULL, `device_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `alarm_rules_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `alarm_rules_products_product` FOREIGN KEY (`tenant_id`, `product_id`) REFERENCES `products` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `alarm_rules_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "alarmrule_tenant_id_id" to table: "alarm_rules"
CREATE UNIQUE INDEX `alarmrule_tenant_id_id` ON `alarm_rules` (`tenant_id`, `id`);
-- Create index "alarmrule_product_id" to table: "alarm_rules"
CREATE INDEX `alarmrule_product_id` ON `alarm_rules` (`product_id`);
-- Create index "alarmrule_device_id" to table: "alarm_rules"
CREATE INDEX `alarmrule_device_id` ON `alarm_rules` (`device_id`);
-- Create "audit_logs" table
CREATE TABLE `audit_logs` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `actor_type` text NOT NULL, `actor_id` text NOT NULL DEFAULT (''), `action` text NOT NULL, `target_type` text NOT NULL DEFAULT (''), `target_id` text NOT NULL DEFAULT (''), `detail` json NULL, `ip` text NOT NULL DEFAULT (''), `outcome` text NOT NULL DEFAULT ('success'), `tenant_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `audit_logs_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "auditlog_tenant_id_id" to table: "audit_logs"
CREATE UNIQUE INDEX `auditlog_tenant_id_id` ON `audit_logs` (`tenant_id`, `id`);
-- Create index "auditlog_tenant_id_target_type_target_id_id" to table: "audit_logs"
CREATE INDEX `auditlog_tenant_id_target_type_target_id_id` ON `audit_logs` (`tenant_id`, `target_type`, `target_id`, `id`);
-- Create index "auditlog_tenant_id_action_created_at" to table: "audit_logs"
CREATE INDEX `auditlog_tenant_id_action_created_at` ON `audit_logs` (`tenant_id`, `action`, `created_at`);
-- Create index "auditlog_tenant_id_actor_id_created_at" to table: "audit_logs"
CREATE INDEX `auditlog_tenant_id_actor_id_created_at` ON `audit_logs` (`tenant_id`, `actor_id`, `created_at`);
-- Create "blob_deletions" table
CREATE TABLE `blob_deletions` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `blob_key` text NOT NULL, `tenant_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `blob_deletions_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "blobdeletion_tenant_id_id" to table: "blob_deletions"
CREATE UNIQUE INDEX `blobdeletion_tenant_id_id` ON `blob_deletions` (`tenant_id`, `id`);
-- Create index "blobdeletion_updated_at" to table: "blob_deletions"
CREATE INDEX `blobdeletion_updated_at` ON `blob_deletions` (`updated_at`);
-- Create index "blobdeletion_tenant_id_blob_key" to table: "blob_deletions"
CREATE INDEX `blobdeletion_tenant_id_blob_key` ON `blob_deletions` (`tenant_id`, `blob_key`);
-- Create "brands" table
CREATE TABLE `brands` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `app_key` text NOT NULL, `name` text NOT NULL, `logo_url` text NOT NULL DEFAULT (''), `primary_color` text NOT NULL DEFAULT (''), `secondary_color` text NOT NULL DEFAULT (''), `dark_mode` text NOT NULL DEFAULT ('system'), `activation_message` text NOT NULL DEFAULT (''), `support_url` text NOT NULL DEFAULT (''), `privacy_url` text NOT NULL DEFAULT (''), `terms_url` text NOT NULL DEFAULT (''), `custom_domain` text NULL, `features` json NOT NULL, `default_locale` text NOT NULL DEFAULT ('zh-CN'), `supported_locales` json NOT NULL, `localized` json NOT NULL, `phone_country_codes` json NOT NULL, `login_methods` json NOT NULL, `regions` json NOT NULL, `terms_version` text NOT NULL DEFAULT (''), `tenant_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `brands_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "brands_app_key_key" to table: "brands"
CREATE UNIQUE INDEX `brands_app_key_key` ON `brands` (`app_key`);
-- Create index "brands_custom_domain_key" to table: "brands"
CREATE UNIQUE INDEX `brands_custom_domain_key` ON `brands` (`custom_domain`);
-- Create index "brand_tenant_id_id" to table: "brands"
CREATE UNIQUE INDEX `brand_tenant_id_id` ON `brands` (`tenant_id`, `id`);
-- Create "chat_messages" table
CREATE TABLE `chat_messages` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `role` text NOT NULL, `text` text NOT NULL DEFAULT (''), `audio_key` text NULL, `emotion` text NOT NULL DEFAULT (''), `tool_name` text NOT NULL DEFAULT (''), `latency_ms` json NULL, `tenant_id` uuid NOT NULL, `session_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `chat_messages_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `chat_messages_chat_sessions_messages` FOREIGN KEY (`tenant_id`, `session_id`) REFERENCES `chat_sessions` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "chatmessage_tenant_id_id" to table: "chat_messages"
CREATE UNIQUE INDEX `chatmessage_tenant_id_id` ON `chat_messages` (`tenant_id`, `id`);
-- Create index "chatmessage_tenant_id_session_id_id" to table: "chat_messages"
CREATE INDEX `chatmessage_tenant_id_session_id_id` ON `chat_messages` (`tenant_id`, `session_id`, `id`);
-- Create "chat_sessions" table
CREATE TABLE `chat_sessions` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `started_at` datetime NOT NULL, `ended_at` datetime NULL, `turn_count` integer NOT NULL DEFAULT (0), `summary` text NOT NULL DEFAULT (''), `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, `agent_id` uuid NULL, `user_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `chat_sessions_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `chat_sessions_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `chat_sessions_agents_agent` FOREIGN KEY (`tenant_id`, `agent_id`) REFERENCES `agents` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `chat_sessions_end_users_user` FOREIGN KEY (`tenant_id`, `user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "chatsession_tenant_id_id" to table: "chat_sessions"
CREATE UNIQUE INDEX `chatsession_tenant_id_id` ON `chat_sessions` (`tenant_id`, `id`);
-- Create index "chatsession_tenant_id_device_id_id" to table: "chat_sessions"
CREATE INDEX `chatsession_tenant_id_device_id_id` ON `chat_sessions` (`tenant_id`, `device_id`, `id`);
-- Create index "chatsession_agent_id" to table: "chat_sessions"
CREATE INDEX `chatsession_agent_id` ON `chat_sessions` (`agent_id`);
-- Create index "chatsession_user_id" to table: "chat_sessions"
CREATE INDEX `chatsession_user_id` ON `chat_sessions` (`user_id`);
-- Create "claim_codes" table
CREATE TABLE `claim_codes` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `code_hash` text NOT NULL, `expires_at` datetime NULL, `used_at` datetime NULL, `revoked_at` datetime NULL, `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, `used_by` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `claim_codes_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `claim_codes_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `claim_codes_end_users_used_by_user` FOREIGN KEY (`tenant_id`, `used_by`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "claimcode_tenant_id_id" to table: "claim_codes"
CREATE UNIQUE INDEX `claimcode_tenant_id_id` ON `claim_codes` (`tenant_id`, `id`);
-- Create index "claimcode_tenant_id_code_hash" to table: "claim_codes"
CREATE UNIQUE INDEX `claimcode_tenant_id_code_hash` ON `claim_codes` (`tenant_id`, `code_hash`);
-- Create index "claimcode_live_device" to table: "claim_codes"
CREATE UNIQUE INDEX `claimcode_live_device` ON `claim_codes` (`device_id`) WHERE used_at IS NULL AND revoked_at IS NULL;
-- Create index "claimcode_device_id" to table: "claim_codes"
CREATE INDEX `claimcode_device_id` ON `claim_codes` (`device_id`);
-- Create index "claimcode_used_by" to table: "claim_codes"
CREATE INDEX `claimcode_used_by` ON `claim_codes` (`used_by`);
-- Create "custom_categories" table
CREATE TABLE `custom_categories` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `key` text NOT NULL, `names` json NOT NULL, `icon` text NOT NULL DEFAULT (''), `color` text NOT NULL DEFAULT (''), `tenant_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `custom_categories_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "customcategory_tenant_id_id" to table: "custom_categories"
CREATE UNIQUE INDEX `customcategory_tenant_id_id` ON `custom_categories` (`tenant_id`, `id`);
-- Create index "customcategory_tenant_id_key" to table: "custom_categories"
CREATE UNIQUE INDEX `customcategory_tenant_id_key` ON `custom_categories` (`tenant_id`, `key`);
-- Create "devices" table
CREATE TABLE `devices` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `device_key` text NOT NULL, `client_id` text NOT NULL DEFAULT (''), `serial_number` text NOT NULL DEFAULT (''), `name` text NOT NULL DEFAULT (''), `status` text NOT NULL DEFAULT ('inactive'), `online` bool NOT NULL DEFAULT (false), `connection_id` text NULL, `link_encrypted` bool NOT NULL DEFAULT (false), `last_seen_at` datetime NULL, `firmware_version` text NOT NULL DEFAULT (''), `component_versions` json NULL, `board_type` text NOT NULL DEFAULT (''), `ip` text NOT NULL DEFAULT (''), `activated_at` datetime NULL, `address` text NOT NULL DEFAULT (''), `parent_since` datetime NULL, `carried` json NULL, `held_since` datetime NULL, `protocol_config` json NOT NULL, `language` text NOT NULL DEFAULT (''), `credential_epoch` integer NOT NULL DEFAULT (0), `metadata` json NOT NULL, `tenant_id` uuid NOT NULL, `group_id` uuid NULL, `parent_id` uuid NULL, `product_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `devices_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `devices_device_groups_group` FOREIGN KEY (`tenant_id`, `group_id`) REFERENCES `device_groups` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `devices_devices_children` FOREIGN KEY (`tenant_id`, `parent_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `devices_products_devices` FOREIGN KEY (`tenant_id`, `product_id`) REFERENCES `products` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `devices_not_own_parent` CHECK (parent_id IS NULL OR parent_id <> id), CONSTRAINT `devices_parent_address` CHECK ((parent_id IS NULL) = (address = '')));
-- Create index "device_tenant_id_id" to table: "devices"
CREATE UNIQUE INDEX `device_tenant_id_id` ON `devices` (`tenant_id`, `id`);
-- Create index "device_product_id_device_key" to table: "devices"
CREATE UNIQUE INDEX `device_product_id_device_key` ON `devices` (`product_id`, `device_key`);
-- Create index "device_tenant_id_product_id_id" to table: "devices"
CREATE INDEX `device_tenant_id_product_id_id` ON `devices` (`tenant_id`, `product_id`, `id`);
-- Create index "device_group_id" to table: "devices"
CREATE INDEX `device_group_id` ON `devices` (`group_id`);
-- Create index "device_parent_address" to table: "devices"
CREATE UNIQUE INDEX `device_parent_address` ON `devices` (`parent_id`, `address`) WHERE parent_id IS NOT NULL;
-- Create index "device_online_tenant" to table: "devices"
CREATE INDEX `device_online_tenant` ON `devices` (`tenant_id`, `id`) WHERE online;
-- Create index "device_online_product" to table: "devices"
CREATE INDEX `device_online_product` ON `devices` (`tenant_id`, `product_id`, `id`) WHERE online;
-- Create index "device_online_last_seen" to table: "devices"
CREATE INDEX `device_online_last_seen` ON `devices` (`last_seen_at`) WHERE online;
-- Create "device_bindings" table
CREATE TABLE `device_bindings` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `role` text NOT NULL, `device_id` uuid NOT NULL, `tenant_id` uuid NOT NULL, `user_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `device_bindings_devices_bindings` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `device_bindings_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `device_bindings_end_users_bindings` FOREIGN KEY (`tenant_id`, `user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "devicebinding_tenant_id_id" to table: "device_bindings"
CREATE UNIQUE INDEX `devicebinding_tenant_id_id` ON `device_bindings` (`tenant_id`, `id`);
-- Create index "devicebinding_user_id_device_id" to table: "device_bindings"
CREATE UNIQUE INDEX `devicebinding_user_id_device_id` ON `device_bindings` (`user_id`, `device_id`);
-- Create index "devicebinding_device_id" to table: "device_bindings"
CREATE INDEX `devicebinding_device_id` ON `device_bindings` (`device_id`);
-- Create index "devicebinding_one_owner" to table: "device_bindings"
CREATE UNIQUE INDEX `devicebinding_one_owner` ON `device_bindings` (`device_id`) WHERE role = 'owner';
-- Create "device_groups" table
CREATE TABLE `device_groups` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `name` text NOT NULL, `kind` text NOT NULL DEFAULT (''), `tenant_id` uuid NOT NULL, `parent_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `device_groups_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `device_groups_device_groups_children` FOREIGN KEY (`tenant_id`, `parent_id`) REFERENCES `device_groups` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `device_groups_not_own_parent` CHECK (parent_id IS NULL OR parent_id <> id));
-- Create index "devicegroup_tenant_id_id" to table: "device_groups"
CREATE UNIQUE INDEX `devicegroup_tenant_id_id` ON `device_groups` (`tenant_id`, `id`);
-- Create index "devicegroup_parent_id" to table: "device_groups"
CREATE INDEX `devicegroup_parent_id` ON `device_groups` (`parent_id`);
-- Create "device_manifests" table
CREATE TABLE `device_manifests` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `services` json NOT NULL, `discovered_at` datetime NOT NULL, `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `device_manifests_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `device_manifests_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "devicemanifest_tenant_id_id" to table: "device_manifests"
CREATE UNIQUE INDEX `devicemanifest_tenant_id_id` ON `device_manifests` (`tenant_id`, `id`);
-- Create index "devicemanifest_device_id" to table: "device_manifests"
CREATE UNIQUE INDEX `devicemanifest_device_id` ON `device_manifests` (`device_id`);
-- Create "device_shadows" table
CREATE TABLE `device_shadows` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `reported` json NOT NULL, `desired` json NOT NULL, `failed` json NOT NULL, `version` integer NOT NULL DEFAULT (0), `device_id` uuid NOT NULL, `tenant_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `device_shadows_devices_shadow` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `device_shadows_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "device_shadows_device_id_key" to table: "device_shadows"
CREATE UNIQUE INDEX `device_shadows_device_id_key` ON `device_shadows` (`device_id`);
-- Create index "deviceshadow_tenant_id_id" to table: "device_shadows"
CREATE UNIQUE INDEX `deviceshadow_tenant_id_id` ON `device_shadows` (`tenant_id`, `id`);
-- Create "end_users" table
CREATE TABLE `end_users` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `phone` text NULL, `email` text NULL, `password_hash` text NULL, `nickname` text NOT NULL DEFAULT (''), `avatar_url` text NOT NULL DEFAULT (''), `status` text NOT NULL DEFAULT ('active'), `locale` text NOT NULL DEFAULT (''), `country` text NOT NULL DEFAULT (''), `last_login_at` datetime NULL, `disabled_at` datetime NULL, `tenant_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `end_users_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `end_users_reachable` CHECK (status = 'deleted' OR phone IS NOT NULL OR email IS NOT NULL));
-- Create index "enduser_tenant_id_id" to table: "end_users"
CREATE UNIQUE INDEX `enduser_tenant_id_id` ON `end_users` (`tenant_id`, `id`);
-- Create index "enduser_tenant_id_phone" to table: "end_users"
CREATE UNIQUE INDEX `enduser_tenant_id_phone` ON `end_users` (`tenant_id`, `phone`);
-- Create index "enduser_tenant_id_email" to table: "end_users"
CREATE UNIQUE INDEX `enduser_tenant_id_email` ON `end_users` (`tenant_id`, `email`);
-- Create "family_members" table
CREATE TABLE `family_members` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `name` text NOT NULL, `role` text NOT NULL, `avatar_url` text NOT NULL DEFAULT (''), `tenant_id` uuid NOT NULL, `owner_user_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `family_members_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `family_members_end_users_owner` FOREIGN KEY (`tenant_id`, `owner_user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "familymember_tenant_id_id" to table: "family_members"
CREATE UNIQUE INDEX `familymember_tenant_id_id` ON `family_members` (`tenant_id`, `id`);
-- Create index "familymember_tenant_id_owner_user_id_id" to table: "family_members"
CREATE INDEX `familymember_tenant_id_owner_user_id_id` ON `family_members` (`tenant_id`, `owner_user_id`, `id`);
-- Create "firmwares" table
CREATE TABLE `firmwares` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `version` text NOT NULL, `board_type` text NOT NULL DEFAULT (''), `component` text NOT NULL DEFAULT (''), `kind` text NOT NULL DEFAULT ('esp'), `chip` text NOT NULL DEFAULT (''), `project_name` text NOT NULL DEFAULT (''), `min_version` text NOT NULL DEFAULT (''), `blob_key` text NOT NULL, `size` integer NOT NULL, `sha256` text NOT NULL, `release_notes` json NOT NULL, `status` text NOT NULL DEFAULT ('draft'), `released_at` datetime NULL, `tenant_id` uuid NOT NULL, `product_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `firmwares_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `firmwares_products_firmwares` FOREIGN KEY (`tenant_id`, `product_id`) REFERENCES `products` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "firmware_tenant_id_id" to table: "firmwares"
CREATE UNIQUE INDEX `firmware_tenant_id_id` ON `firmwares` (`tenant_id`, `id`);
-- Create index "firmware_product_id_component_board_type_version" to table: "firmwares"
CREATE UNIQUE INDEX `firmware_product_id_component_board_type_version` ON `firmwares` (`product_id`, `component`, `board_type`, `version`);
-- Create "image_uploads" table
CREATE TABLE `image_uploads` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `blob_key` text NOT NULL, `tenant_id` uuid NOT NULL, `user_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `image_uploads_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `image_uploads_end_users_user` FOREIGN KEY (`tenant_id`, `user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "imageupload_tenant_id_id" to table: "image_uploads"
CREATE UNIQUE INDEX `imageupload_tenant_id_id` ON `image_uploads` (`tenant_id`, `id`);
-- Create index "imageupload_user_id" to table: "image_uploads"
CREATE INDEX `imageupload_user_id` ON `image_uploads` (`user_id`);
-- Create "ota_campaigns" table
CREATE TABLE `ota_campaigns` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `name` text NOT NULL DEFAULT (''), `target` text NOT NULL, `percent` integer NOT NULL DEFAULT (100), `device_ids` json NOT NULL, `reinstall` bool NOT NULL DEFAULT (false), `restart` bool NOT NULL DEFAULT (false), `window_start` text NOT NULL DEFAULT (''), `window_end` text NOT NULL DEFAULT (''), `timezone` text NOT NULL DEFAULT (''), `failure_percent` integer NOT NULL DEFAULT (20), `failure_minimum` integer NOT NULL DEFAULT (10), `status` text NOT NULL DEFAULT ('draft'), `pause_reason` text NOT NULL DEFAULT (''), `started_at` datetime NULL, `finished_at` datetime NULL, `tenant_id` uuid NOT NULL, `firmware_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `ota_campaigns_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `ota_campaigns_firmwares_firmware` FOREIGN KEY (`tenant_id`, `firmware_id`) REFERENCES `firmwares` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "otacampaign_tenant_id_id" to table: "ota_campaigns"
CREATE UNIQUE INDEX `otacampaign_tenant_id_id` ON `ota_campaigns` (`tenant_id`, `id`);
-- Create index "otacampaign_firmware_id" to table: "ota_campaigns"
CREATE INDEX `otacampaign_firmware_id` ON `ota_campaigns` (`firmware_id`);
-- Create index "otacampaign_tenant_id_status_id" to table: "ota_campaigns"
CREATE INDEX `otacampaign_tenant_id_status_id` ON `ota_campaigns` (`tenant_id`, `status`, `id`);
-- Create "ota_records" table
CREATE TABLE `ota_records` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `component` text NOT NULL DEFAULT (''), `source` text NOT NULL, `from_version` text NOT NULL DEFAULT (''), `to_version` text NOT NULL, `status` text NOT NULL DEFAULT ('pending'), `open` bool NOT NULL DEFAULT (true), `force` bool NOT NULL DEFAULT (false), `attempts` integer NOT NULL DEFAULT (0), `failures` integer NOT NULL DEFAULT (0), `error` text NOT NULL DEFAULT (''), `requested_at` datetime NOT NULL, `offered_at` datetime NULL, `fetched_at` datetime NULL, `restarted_at` datetime NULL, `awaiting_restart` bool NOT NULL DEFAULT (false), `finished_at` datetime NULL, `campaign_id` uuid NULL, `tenant_id` uuid NOT NULL, `firmware_id` uuid NOT NULL, `device_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `ota_records_ota_campaigns_records` FOREIGN KEY (`tenant_id`, `campaign_id`) REFERENCES `ota_campaigns` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `ota_records_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `ota_records_firmwares_firmware` FOREIGN KEY (`tenant_id`, `firmware_id`) REFERENCES `firmwares` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `ota_records_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "otarecord_tenant_id_id" to table: "ota_records"
CREATE UNIQUE INDEX `otarecord_tenant_id_id` ON `ota_records` (`tenant_id`, `id`);
-- Create index "otarecord_device_id_firmware_id" to table: "ota_records"
CREATE UNIQUE INDEX `otarecord_device_id_firmware_id` ON `ota_records` (`device_id`, `firmware_id`);
-- Create index "ota_record_one_open" to table: "ota_records"
CREATE UNIQUE INDEX `ota_record_one_open` ON `ota_records` (`device_id`, `component`) WHERE open;
-- Create index "otarecord_campaign_id_status" to table: "ota_records"
CREATE INDEX `otarecord_campaign_id_status` ON `ota_records` (`campaign_id`, `status`);
-- Create index "otarecord_open_status" to table: "ota_records"
CREATE INDEX `otarecord_open_status` ON `ota_records` (`open`, `status`);
-- Create index "otarecord_tenant_id_device_id_id" to table: "ota_records"
CREATE INDEX `otarecord_tenant_id_device_id_id` ON `ota_records` (`tenant_id`, `device_id`, `id`);
-- Create "pending_commands" table
CREATE TABLE `pending_commands` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `kind` text NOT NULL DEFAULT ('service'), `service` text NOT NULL DEFAULT (''), `arguments` json NOT NULL, `status` text NOT NULL DEFAULT ('pending'), `result` json NULL, `error` text NOT NULL DEFAULT (''), `error_code` text NOT NULL DEFAULT (''), `expires_at` datetime NOT NULL, `delivered_at` datetime NULL, `finished_at` datetime NULL, `created_by` text NOT NULL DEFAULT (''), `subject_id` uuid NULL, `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `pending_commands_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `pending_commands_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `pending_commands_service` CHECK ((kind = 'service') = (service <> '')));
-- Create index "pendingcommand_tenant_id_id" to table: "pending_commands"
CREATE UNIQUE INDEX `pendingcommand_tenant_id_id` ON `pending_commands` (`tenant_id`, `id`);
-- Create index "pendingcommand_device_id_status" to table: "pending_commands"
CREATE INDEX `pendingcommand_device_id_status` ON `pending_commands` (`device_id`, `status`);
-- Create "products" table
CREATE TABLE `products` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `key` text NOT NULL, `name` text NOT NULL, `category` text NOT NULL, `protocol` text NOT NULL, `capabilities` json NOT NULL, `thing_model` json NOT NULL, `board_types` json NOT NULL, `provisioning` text NOT NULL DEFAULT ('activation_code'), `protocol_config` json NOT NULL, `is_default` bool NOT NULL DEFAULT (false), `status` text NOT NULL DEFAULT ('active'), `require_proof` bool NOT NULL DEFAULT (false), `allow_plaintext_control` bool NOT NULL DEFAULT (false), `presentation` json NOT NULL, `display` json NOT NULL, `tenant_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `products_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "products_key_key" to table: "products"
CREATE UNIQUE INDEX `products_key_key` ON `products` (`key`);
-- Create index "product_tenant_id_id" to table: "products"
CREATE UNIQUE INDEX `product_tenant_id_id` ON `products` (`tenant_id`, `id`);
-- Create index "product_one_default" to table: "products"
CREATE UNIQUE INDEX `product_one_default` ON `products` (`tenant_id`) WHERE is_default;
-- Create "provider_credentials" table
CREATE TABLE `provider_credentials` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `kind` text NOT NULL, `provider` text NOT NULL, `name` text NOT NULL, `config` json NOT NULL, `secret` blob NULL, `enabled` bool NOT NULL DEFAULT (true), `is_default` bool NOT NULL DEFAULT (false), `languages` json NOT NULL, `tenant_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `provider_credentials_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "providercredential_tenant_id_id" to table: "provider_credentials"
CREATE UNIQUE INDEX `providercredential_tenant_id_id` ON `provider_credentials` (`tenant_id`, `id`);
-- Create index "providercredential_tenant_id_kind_name" to table: "provider_credentials"
CREATE UNIQUE INDEX `providercredential_tenant_id_kind_name` ON `provider_credentials` (`tenant_id`, `kind`, `name`);
-- Create index "providercredential_one_default" to table: "provider_credentials"
CREATE UNIQUE INDEX `providercredential_one_default` ON `provider_credentials` (`tenant_id`, `kind`) WHERE is_default;
-- Create "refresh_tokens" table
CREATE TABLE `refresh_tokens` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `token_hash` text NOT NULL, `family_id` uuid NOT NULL, `expires_at` datetime NOT NULL, `used_at` datetime NULL, `revoked_at` datetime NULL, `ip` text NOT NULL DEFAULT (''), `user_agent` text NOT NULL DEFAULT (''), `tenant_id` uuid NOT NULL, `user_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `refresh_tokens_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `refresh_tokens_end_users_user` FOREIGN KEY (`tenant_id`, `user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "refresh_tokens_token_hash_key" to table: "refresh_tokens"
CREATE UNIQUE INDEX `refresh_tokens_token_hash_key` ON `refresh_tokens` (`token_hash`);
-- Create index "refreshtoken_tenant_id_id" to table: "refresh_tokens"
CREATE UNIQUE INDEX `refreshtoken_tenant_id_id` ON `refresh_tokens` (`tenant_id`, `id`);
-- Create index "refreshtoken_user_id" to table: "refresh_tokens"
CREATE INDEX `refreshtoken_user_id` ON `refresh_tokens` (`user_id`);
-- Create index "refreshtoken_family_id" to table: "refresh_tokens"
CREATE INDEX `refreshtoken_family_id` ON `refresh_tokens` (`family_id`);
-- Create index "refreshtoken_expires_at" to table: "refresh_tokens"
CREATE INDEX `refreshtoken_expires_at` ON `refresh_tokens` (`expires_at`);
-- Create "telemetry_samples" table
CREATE TABLE `telemetry_samples` (`id` integer NOT NULL PRIMARY KEY AUTOINCREMENT, `at_ms` integer NOT NULL, `received_ms` integer NOT NULL DEFAULT (0), `value` real NULL, `text` text NULL, `quality` text NOT NULL DEFAULT (''), `tenant_id` uuid NOT NULL, `series_id` integer NOT NULL, CONSTRAINT `telemetry_samples_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `telemetry_samples_telemetry_series_series` FOREIGN KEY (`tenant_id`, `series_id`) REFERENCES `telemetry_series` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "telemetrysample_series_id_at_ms" to table: "telemetry_samples"
CREATE UNIQUE INDEX `telemetrysample_series_id_at_ms` ON `telemetry_samples` (`series_id`, `at_ms`);
-- Create "telemetry_series" table
CREATE TABLE `telemetry_series` (`id` integer NOT NULL PRIMARY KEY AUTOINCREMENT, `device_id` uuid NOT NULL, `property` text NOT NULL, `tenant_id` uuid NOT NULL, CONSTRAINT `telemetry_series_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "telemetryseries_tenant_id_id" to table: "telemetry_series"
CREATE UNIQUE INDEX `telemetryseries_tenant_id_id` ON `telemetry_series` (`tenant_id`, `id`);
-- Create index "telemetryseries_tenant_id_device_id_property" to table: "telemetry_series"
CREATE UNIQUE INDEX `telemetryseries_tenant_id_device_id_property` ON `telemetry_series` (`tenant_id`, `device_id`, `property`);
-- Create "telemetry_states" table
CREATE TABLE `telemetry_states` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `properties` json NOT NULL, `version` integer NOT NULL DEFAULT (0), `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `telemetry_states_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `telemetry_states_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "telemetrystate_tenant_id_id" to table: "telemetry_states"
CREATE UNIQUE INDEX `telemetrystate_tenant_id_id` ON `telemetry_states` (`tenant_id`, `id`);
-- Create index "telemetrystate_device_id" to table: "telemetry_states"
CREATE UNIQUE INDEX `telemetrystate_device_id` ON `telemetry_states` (`device_id`);
-- Create "tenants" table
CREATE TABLE `tenants` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `name` text NOT NULL, `slug` text NOT NULL, `status` text NOT NULL DEFAULT ('active'), `timezone` text NOT NULL DEFAULT ('Asia/Shanghai'), `default_locale` text NOT NULL DEFAULT ('zh-CN'), PRIMARY KEY (`id`));
-- Create index "tenants_slug_key" to table: "tenants"
CREATE UNIQUE INDEX `tenants_slug_key` ON `tenants` (`slug`);
-- Create "usage_records" table
CREATE TABLE `usage_records` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `day` text NOT NULL, `device_id` uuid NOT NULL, `asr_seconds` real NOT NULL DEFAULT (0), `tts_chars` integer NOT NULL DEFAULT (0), `llm_input_tokens` integer NOT NULL DEFAULT (0), `llm_output_tokens` integer NOT NULL DEFAULT (0), `tenant_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `usage_records_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION);
-- Create index "usagerecord_tenant_id_id" to table: "usage_records"
CREATE UNIQUE INDEX `usagerecord_tenant_id_id` ON `usage_records` (`tenant_id`, `id`);
-- Create index "usagerecord_tenant_id_day_device_id" to table: "usage_records"
CREATE UNIQUE INDEX `usagerecord_tenant_id_day_device_id` ON `usage_records` (`tenant_id`, `day`, `device_id`);
-- Create index "usagerecord_tenant_id_device_id_day" to table: "usage_records"
CREATE INDEX `usagerecord_tenant_id_device_id_day` ON `usage_records` (`tenant_id`, `device_id`, `day`);
-- Create "voices" table
CREATE TABLE `voices` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `provider` text NOT NULL, `provider_voice_id` text NOT NULL, `name` text NOT NULL, `gender` text NOT NULL DEFAULT ('neutral'), `language` text NOT NULL, `sample_url` text NOT NULL DEFAULT (''), `tags` json NOT NULL, `enabled` bool NOT NULL DEFAULT (true), `kind` text NOT NULL DEFAULT ('preset'), `status` text NOT NULL DEFAULT ('ready'), `failure_code` text NOT NULL DEFAULT (''), `sample_key` text NOT NULL DEFAULT (''), `consented_at` datetime NULL, `tenant_id` uuid NOT NULL, `owner_user_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `voices_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `voices_end_users_owner` FOREIGN KEY (`tenant_id`, `owner_user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `voices_cloned_owned` CHECK ((kind = 'cloned') = (owner_user_id IS NOT NULL)));
-- Create index "voice_tenant_id_id" to table: "voices"
CREATE UNIQUE INDEX `voice_tenant_id_id` ON `voices` (`tenant_id`, `id`);
-- Create index "voice_tenant_id_provider_provider_voice_id" to table: "voices"
CREATE UNIQUE INDEX `voice_tenant_id_provider_provider_voice_id` ON `voices` (`tenant_id`, `provider`, `provider_voice_id`);
-- Create index "voice_tenant_id_owner_user_id_id" to table: "voices"
CREATE INDEX `voice_tenant_id_owner_user_id_id` ON `voices` (`tenant_id`, `owner_user_id`, `id`);
-- Create "voice_device_settings" table
CREATE TABLE `voice_device_settings` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `wake_sensitivity` text NULL, `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, `agent_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `voice_device_settings_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `voice_device_settings_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `voice_device_settings_agents_agent` FOREIGN KEY (`tenant_id`, `agent_id`) REFERENCES `agents` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "voicedevicesetting_tenant_id_id" to table: "voice_device_settings"
CREATE UNIQUE INDEX `voicedevicesetting_tenant_id_id` ON `voice_device_settings` (`tenant_id`, `id`);
-- Create index "voicedevicesetting_device_id" to table: "voice_device_settings"
CREATE UNIQUE INDEX `voicedevicesetting_device_id` ON `voice_device_settings` (`device_id`);
-- Create index "voicedevicesetting_agent_id" to table: "voice_device_settings"
CREATE INDEX `voicedevicesetting_agent_id` ON `voice_device_settings` (`agent_id`);
-- Create "voice_product_settings" table
CREATE TABLE `voice_product_settings` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `wake_sensitivity` text NOT NULL DEFAULT ('medium'), `wake_second_check` bool NOT NULL DEFAULT (false), `tenant_id` uuid NOT NULL, `product_id` uuid NOT NULL, `default_agent_id` uuid NULL, `wake_model_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `voice_product_settings_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `voice_product_settings_products_product` FOREIGN KEY (`tenant_id`, `product_id`) REFERENCES `products` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `voice_product_settings_agents_default_agent` FOREIGN KEY (`tenant_id`, `default_agent_id`) REFERENCES `agents` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `voice_product_settings_wake_models_wake_model` FOREIGN KEY (`tenant_id`, `wake_model_id`) REFERENCES `wake_models` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "voiceproductsetting_tenant_id_id" to table: "voice_product_settings"
CREATE UNIQUE INDEX `voiceproductsetting_tenant_id_id` ON `voice_product_settings` (`tenant_id`, `id`);
-- Create index "voiceproductsetting_product_id" to table: "voice_product_settings"
CREATE UNIQUE INDEX `voiceproductsetting_product_id` ON `voice_product_settings` (`product_id`);
-- Create index "voiceproductsetting_default_agent_id" to table: "voice_product_settings"
CREATE INDEX `voiceproductsetting_default_agent_id` ON `voice_product_settings` (`default_agent_id`);
-- Create index "voiceproductsetting_wake_model_id" to table: "voice_product_settings"
CREATE INDEX `voiceproductsetting_wake_model_id` ON `voice_product_settings` (`wake_model_id`);
-- Create "wake_check_consents" table
CREATE TABLE `wake_check_consents` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `provider` text NOT NULL, `version` text NOT NULL, `granted_at` datetime NOT NULL, `revoked_at` datetime NULL, `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, `user_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `wake_check_consents_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `wake_check_consents_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `wake_check_consents_end_users_user` FOREIGN KEY (`tenant_id`, `user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "wakecheckconsent_tenant_id_id" to table: "wake_check_consents"
CREATE UNIQUE INDEX `wakecheckconsent_tenant_id_id` ON `wake_check_consents` (`tenant_id`, `id`);
-- Create index "wake_check_consent_active" to table: "wake_check_consents"
CREATE UNIQUE INDEX `wake_check_consent_active` ON `wake_check_consents` (`device_id`) WHERE revoked_at IS NULL;
-- Create index "wakecheckconsent_device_id" to table: "wake_check_consents"
CREATE INDEX `wakecheckconsent_device_id` ON `wake_check_consents` (`device_id`);
-- Create index "wakecheckconsent_user_id" to table: "wake_check_consents"
CREATE INDEX `wakecheckconsent_user_id` ON `wake_check_consents` (`user_id`);
-- Create "wake_consents" table
CREATE TABLE `wake_consents` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `version` text NOT NULL, `granted_at` datetime NOT NULL, `revoked_at` datetime NULL, `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, `user_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `wake_consents_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `wake_consents_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `wake_consents_end_users_user` FOREIGN KEY (`tenant_id`, `user_id`) REFERENCES `end_users` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Create index "wakeconsent_tenant_id_id" to table: "wake_consents"
CREATE UNIQUE INDEX `wakeconsent_tenant_id_id` ON `wake_consents` (`tenant_id`, `id`);
-- Create index "wake_consent_active" to table: "wake_consents"
CREATE UNIQUE INDEX `wake_consent_active` ON `wake_consents` (`device_id`) WHERE revoked_at IS NULL;
-- Create index "wakeconsent_device_id" to table: "wake_consents"
CREATE INDEX `wakeconsent_device_id` ON `wake_consents` (`device_id`);
-- Create index "wakeconsent_user_id" to table: "wake_consents"
CREATE INDEX `wakeconsent_user_id` ON `wake_consents` (`user_id`);
-- Create "wake_models" table
CREATE TABLE `wake_models` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `version` text NOT NULL, `engine` text NOT NULL, `chip` text NOT NULL, `notes` text NOT NULL DEFAULT (''), `state` text NOT NULL DEFAULT ('draft'), `blob_key` text NOT NULL DEFAULT (''), `size` integer NOT NULL DEFAULT (0), `sha256` text NOT NULL DEFAULT (''), `tenant_id` uuid NOT NULL, `wake_word_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `wake_models_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `wake_models_wake_words_wake_word` FOREIGN KEY (`tenant_id`, `wake_word_id`) REFERENCES `wake_words` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "wakemodel_tenant_id_id" to table: "wake_models"
CREATE UNIQUE INDEX `wakemodel_tenant_id_id` ON `wake_models` (`tenant_id`, `id`);
-- Create index "wakemodel_wake_word_id_version_chip" to table: "wake_models"
CREATE UNIQUE INDEX `wakemodel_wake_word_id_version_chip` ON `wake_models` (`wake_word_id`, `version`, `chip`);
-- Create "wake_samples" table
CREATE TABLE `wake_samples` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `blob_key` text NOT NULL, `size` integer NOT NULL, `duration_ms` integer NOT NULL, `language` text NOT NULL DEFAULT (''), `model_version` text NOT NULL DEFAULT (''), `sensitivity` text NOT NULL DEFAULT (''), `expires_at` datetime NOT NULL, `tenant_id` uuid NOT NULL, `device_id` uuid NOT NULL, `consent_id` uuid NOT NULL, `covered_by_id` uuid NULL, PRIMARY KEY (`id`), CONSTRAINT `wake_samples_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `wake_samples_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `wake_samples_wake_consents_consent` FOREIGN KEY (`tenant_id`, `consent_id`) REFERENCES `wake_consents` (`tenant_id`, `id`) ON DELETE CASCADE, CONSTRAINT `wake_samples_wake_consents_covered_by` FOREIGN KEY (`tenant_id`, `covered_by_id`) REFERENCES `wake_consents` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "wakesample_tenant_id_id" to table: "wake_samples"
CREATE UNIQUE INDEX `wakesample_tenant_id_id` ON `wake_samples` (`tenant_id`, `id`);
-- Create index "wakesample_device_id" to table: "wake_samples"
CREATE INDEX `wakesample_device_id` ON `wake_samples` (`device_id`);
-- Create index "wakesample_consent_id" to table: "wake_samples"
CREATE INDEX `wakesample_consent_id` ON `wake_samples` (`consent_id`);
-- Create index "wakesample_covered_by_id" to table: "wake_samples"
CREATE INDEX `wakesample_covered_by_id` ON `wake_samples` (`covered_by_id`);
-- Create index "wakesample_expires_at" to table: "wake_samples"
CREATE INDEX `wakesample_expires_at` ON `wake_samples` (`expires_at`);
-- Create "wake_stats" table
CREATE TABLE `wake_stats` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `day` text NOT NULL, `model_version` text NOT NULL DEFAULT (''), `firmware_version` text NOT NULL DEFAULT (''), `sensitivity` text NOT NULL DEFAULT (''), `wakes` integer NOT NULL DEFAULT (0), `followed_speech` integer NOT NULL DEFAULT (0), `followed_silence` integer NOT NULL DEFAULT (0), `check_accepted` integer NOT NULL DEFAULT (0), `check_rejected` integer NOT NULL DEFAULT (0), `check_failed` integer NOT NULL DEFAULT (0), `tenant_id` uuid NOT NULL, `product_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `wake_stats_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `wake_stats_products_product` FOREIGN KEY (`tenant_id`, `product_id`) REFERENCES `products` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "wakestat_tenant_id_id" to table: "wake_stats"
CREATE UNIQUE INDEX `wakestat_tenant_id_id` ON `wake_stats` (`tenant_id`, `id`);
-- Create index "wakestat_product_id_day_model_v_7e6bfb80bba7b2c302b6cf70f0c09d5b" to table: "wake_stats"
CREATE UNIQUE INDEX `wakestat_product_id_day_model_v_7e6bfb80bba7b2c302b6cf70f0c09d5b` ON `wake_stats` (`product_id`, `day`, `model_version`, `firmware_version`, `sensitivity`);
-- Create "wake_words" table
CREATE TABLE `wake_words` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `text` text NOT NULL, `language` text NOT NULL, `status` text NOT NULL DEFAULT ('active'), `tenant_id` uuid NOT NULL, `product_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `wake_words_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `wake_words_products_product` FOREIGN KEY (`tenant_id`, `product_id`) REFERENCES `products` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Create index "wakeword_tenant_id_id" to table: "wake_words"
CREATE UNIQUE INDEX `wakeword_tenant_id_id` ON `wake_words` (`tenant_id`, `id`);
-- Create index "wakeword_product_id_text_language" to table: "wake_words"
CREATE UNIQUE INDEX `wakeword_product_id_text_language` ON `wake_words` (`product_id`, `text`, `language`);
