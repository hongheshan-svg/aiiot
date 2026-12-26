-- Modify "devices" table
ALTER TABLE "devices" ADD COLUMN "component_versions" jsonb NULL;
-- Modify "ota_campaigns" table
ALTER TABLE "ota_campaigns" ADD COLUMN "name" character varying NOT NULL DEFAULT '', ADD COLUMN "reinstall" boolean NOT NULL DEFAULT false, ADD COLUMN "restart" boolean NOT NULL DEFAULT false, ADD COLUMN "window_start" character varying NOT NULL DEFAULT '', ADD COLUMN "window_end" character varying NOT NULL DEFAULT '', ADD COLUMN "timezone" character varying NOT NULL DEFAULT '', ADD COLUMN "failure_percent" bigint NOT NULL DEFAULT 20, ADD COLUMN "failure_minimum" bigint NOT NULL DEFAULT 10, ADD COLUMN "pause_reason" character varying NOT NULL DEFAULT '', ADD COLUMN "started_at" timestamptz NULL, ADD COLUMN "finished_at" timestamptz NULL;
-- Modify "firmwares" table. Nothing could write release notes before.
ALTER TABLE "firmwares" ALTER COLUMN "release_notes" DROP DEFAULT, ALTER COLUMN "release_notes" TYPE jsonb USING '{}'::jsonb, DROP COLUMN "force", ADD COLUMN "kind" character varying NOT NULL DEFAULT 'esp', ADD COLUMN "chip" character varying NOT NULL DEFAULT '', ADD COLUMN "project_name" character varying NOT NULL DEFAULT '', ADD COLUMN "min_version" character varying NOT NULL DEFAULT '', ADD COLUMN "released_at" timestamptz NULL;
-- Drop index "otarecord_campaign_id_device_id" from table: "ota_records"
DROP INDEX "otarecord_campaign_id_device_id";
-- Modify "ota_records" table
ALTER TABLE "ota_records" DROP CONSTRAINT "ota_records_ota_campaigns_records", ALTER COLUMN "error" TYPE character varying, ALTER COLUMN "campaign_id" DROP NOT NULL, ADD COLUMN "component" character varying NOT NULL DEFAULT '', ADD COLUMN "source" character varying NOT NULL, ADD COLUMN "open" boolean NOT NULL DEFAULT true, ADD COLUMN "force" boolean NOT NULL DEFAULT false, ADD COLUMN "attempts" bigint NOT NULL DEFAULT 0, ADD COLUMN "failures" bigint NOT NULL DEFAULT 0, ADD COLUMN "requested_at" timestamptz NOT NULL, ADD COLUMN "offered_at" timestamptz NULL, ADD COLUMN "fetched_at" timestamptz NULL, ADD COLUMN "restarted_at" timestamptz NULL, ADD COLUMN "awaiting_restart" boolean NOT NULL DEFAULT false, ADD COLUMN "finished_at" timestamptz NULL, ADD COLUMN "firmware_id" uuid NOT NULL, ADD CONSTRAINT "ota_records_ota_campaigns_records" FOREIGN KEY ("tenant_id", "campaign_id") REFERENCES "ota_campaigns" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "ota_records_firmwares_firmware" FOREIGN KEY ("tenant_id", "firmware_id") REFERENCES "firmwares" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE NO ACTION;
-- Create index "ota_record_one_open" to table: "ota_records"
CREATE UNIQUE INDEX "ota_record_one_open" ON "ota_records" ("device_id", "component") WHERE open;
-- Create index "otarecord_device_id_firmware_id" to table: "ota_records"
CREATE UNIQUE INDEX "otarecord_device_id_firmware_id" ON "ota_records" ("device_id", "firmware_id");
-- Create index "otarecord_open_status" to table: "ota_records"
CREATE INDEX "otarecord_open_status" ON "ota_records" ("open", "status");
