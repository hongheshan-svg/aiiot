-- Disable the enforcement of foreign-keys constraints
PRAGMA foreign_keys = off;
-- Add column "component_versions" to table: "devices"
ALTER TABLE `devices` ADD COLUMN `component_versions` json NULL;
-- Create "new_firmwares" table
CREATE TABLE `new_firmwares` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `version` text NOT NULL, `board_type` text NOT NULL DEFAULT (''), `component` text NOT NULL DEFAULT (''), `kind` text NOT NULL DEFAULT ('esp'), `chip` text NOT NULL DEFAULT (''), `project_name` text NOT NULL DEFAULT (''), `min_version` text NOT NULL DEFAULT (''), `blob_key` text NOT NULL, `size` integer NOT NULL, `sha256` text NOT NULL, `release_notes` json NOT NULL, `status` text NOT NULL DEFAULT ('draft'), `released_at` datetime NULL, `tenant_id` uuid NOT NULL, `product_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `firmwares_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `firmwares_products_firmwares` FOREIGN KEY (`tenant_id`, `product_id`) REFERENCES `products` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Copy rows from old table "firmwares" to new temporary table "new_firmwares"
INSERT INTO `new_firmwares` (`id`, `created_at`, `updated_at`, `version`, `board_type`, `component`, `blob_key`, `size`, `sha256`, `release_notes`, `status`, `tenant_id`, `product_id`) SELECT `id`, `created_at`, `updated_at`, `version`, `board_type`, `component`, `blob_key`, `size`, `sha256`, `release_notes`, `status`, `tenant_id`, `product_id` FROM `firmwares`;
-- Drop "firmwares" table after copying rows
DROP TABLE `firmwares`;
-- Rename temporary table "new_firmwares" to "firmwares"
ALTER TABLE `new_firmwares` RENAME TO `firmwares`;
-- Create index "firmware_tenant_id_id" to table: "firmwares"
CREATE UNIQUE INDEX `firmware_tenant_id_id` ON `firmwares` (`tenant_id`, `id`);
-- Create index "firmware_product_id_component_board_type_version" to table: "firmwares"
CREATE UNIQUE INDEX `firmware_product_id_component_board_type_version` ON `firmwares` (`product_id`, `component`, `board_type`, `version`);
-- Create "new_ota_campaigns" table
CREATE TABLE `new_ota_campaigns` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `name` text NOT NULL DEFAULT (''), `target` text NOT NULL, `percent` integer NOT NULL DEFAULT (100), `device_ids` json NOT NULL, `reinstall` bool NOT NULL DEFAULT (false), `restart` bool NOT NULL DEFAULT (false), `window_start` text NOT NULL DEFAULT (''), `window_end` text NOT NULL DEFAULT (''), `timezone` text NOT NULL DEFAULT (''), `failure_percent` integer NOT NULL DEFAULT (20), `failure_minimum` integer NOT NULL DEFAULT (10), `status` text NOT NULL DEFAULT ('draft'), `pause_reason` text NOT NULL DEFAULT (''), `started_at` datetime NULL, `finished_at` datetime NULL, `tenant_id` uuid NOT NULL, `firmware_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `ota_campaigns_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `ota_campaigns_firmwares_firmware` FOREIGN KEY (`tenant_id`, `firmware_id`) REFERENCES `firmwares` (`tenant_id`, `id`) ON DELETE NO ACTION);
-- Copy rows from old table "ota_campaigns" to new temporary table "new_ota_campaigns"
INSERT INTO `new_ota_campaigns` (`id`, `created_at`, `updated_at`, `target`, `percent`, `device_ids`, `status`, `tenant_id`, `firmware_id`) SELECT `id`, `created_at`, `updated_at`, `target`, `percent`, `device_ids`, `status`, `tenant_id`, `firmware_id` FROM `ota_campaigns`;
-- Drop "ota_campaigns" table after copying rows
DROP TABLE `ota_campaigns`;
-- Rename temporary table "new_ota_campaigns" to "ota_campaigns"
ALTER TABLE `new_ota_campaigns` RENAME TO `ota_campaigns`;
-- Create index "otacampaign_tenant_id_id" to table: "ota_campaigns"
CREATE UNIQUE INDEX `otacampaign_tenant_id_id` ON `ota_campaigns` (`tenant_id`, `id`);
-- Create index "otacampaign_firmware_id" to table: "ota_campaigns"
CREATE INDEX `otacampaign_firmware_id` ON `ota_campaigns` (`firmware_id`);
-- Create index "otacampaign_tenant_id_status_id" to table: "ota_campaigns"
CREATE INDEX `otacampaign_tenant_id_status_id` ON `ota_campaigns` (`tenant_id`, `status`, `id`);
-- Create "new_ota_records" table
CREATE TABLE `new_ota_records` (`id` uuid NOT NULL, `created_at` datetime NOT NULL, `updated_at` datetime NOT NULL, `component` text NOT NULL DEFAULT (''), `source` text NOT NULL, `from_version` text NOT NULL DEFAULT (''), `to_version` text NOT NULL, `status` text NOT NULL DEFAULT ('pending'), `open` bool NOT NULL DEFAULT (true), `force` bool NOT NULL DEFAULT (false), `attempts` integer NOT NULL DEFAULT (0), `failures` integer NOT NULL DEFAULT (0), `error` text NOT NULL DEFAULT (''), `requested_at` datetime NOT NULL, `offered_at` datetime NULL, `fetched_at` datetime NULL, `restarted_at` datetime NULL, `awaiting_restart` bool NOT NULL DEFAULT (false), `finished_at` datetime NULL, `campaign_id` uuid NULL, `tenant_id` uuid NOT NULL, `firmware_id` uuid NOT NULL, `device_id` uuid NOT NULL, PRIMARY KEY (`id`), CONSTRAINT `ota_records_ota_campaigns_records` FOREIGN KEY (`tenant_id`, `campaign_id`) REFERENCES `ota_campaigns` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `ota_records_tenants_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`) ON DELETE NO ACTION, CONSTRAINT `ota_records_firmwares_firmware` FOREIGN KEY (`tenant_id`, `firmware_id`) REFERENCES `firmwares` (`tenant_id`, `id`) ON DELETE NO ACTION, CONSTRAINT `ota_records_devices_device` FOREIGN KEY (`tenant_id`, `device_id`) REFERENCES `devices` (`tenant_id`, `id`) ON DELETE CASCADE);
-- Copy rows from old table "ota_records" to new temporary table "new_ota_records"
INSERT INTO `new_ota_records` (`id`, `created_at`, `updated_at`, `from_version`, `to_version`, `status`, `error`, `campaign_id`, `tenant_id`, `device_id`) SELECT `id`, `created_at`, `updated_at`, `from_version`, `to_version`, `status`, `error`, `campaign_id`, `tenant_id`, `device_id` FROM `ota_records`;
-- Drop "ota_records" table after copying rows
DROP TABLE `ota_records`;
-- Rename temporary table "new_ota_records" to "ota_records"
ALTER TABLE `new_ota_records` RENAME TO `ota_records`;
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
-- Enable back the enforcement of foreign-keys constraints
PRAGMA foreign_keys = on;
