-- Create "push_deliveries" table
CREATE TABLE "push_deliveries" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "stage" character varying NOT NULL, "repeat_key" character varying NOT NULL, "status" character varying NOT NULL DEFAULT 'pending', "held" character varying NOT NULL DEFAULT 'none', "due_at" timestamptz NOT NULL, "attempts" bigint NOT NULL DEFAULT 0, "batch" uuid NULL, "sent_at" timestamptz NULL, "done_phones" jsonb NOT NULL, "reason" character varying NOT NULL DEFAULT '', "tenant_id" uuid NOT NULL, "alarm_id" uuid NOT NULL, "user_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "push_deliveries_alarms_alarm" FOREIGN KEY ("tenant_id", "alarm_id") REFERENCES "alarms" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "push_deliveries_end_users_user" FOREIGN KEY ("tenant_id", "user_id") REFERENCES "end_users" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "push_deliveries_tenants_tenant" FOREIGN KEY ("tenant_id") REFERENCES "tenants" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "pushdelivery_alarm_id_user_id_stage" to table: "push_deliveries"
CREATE UNIQUE INDEX "pushdelivery_alarm_id_user_id_stage" ON "push_deliveries" ("alarm_id", "user_id", "stage");
-- Create index "pushdelivery_status_updated_at" to table: "push_deliveries"
CREATE INDEX "pushdelivery_status_updated_at" ON "push_deliveries" ("status", "updated_at");
-- Create index "pushdelivery_tenant_id_id" to table: "push_deliveries"
CREATE UNIQUE INDEX "pushdelivery_tenant_id_id" ON "push_deliveries" ("tenant_id", "id");
-- Create index "pushdelivery_user_id_sent_at" to table: "push_deliveries"
CREATE INDEX "pushdelivery_user_id_sent_at" ON "push_deliveries" ("user_id", "sent_at");
-- Create index "pushdelivery_user_id_status" to table: "push_deliveries"
CREATE INDEX "pushdelivery_user_id_status" ON "push_deliveries" ("user_id", "status");
-- Create "push_events" table
CREATE TABLE "push_events" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "stage" character varying NOT NULL, "pending" boolean NOT NULL DEFAULT true, "due_at" timestamptz NOT NULL, "attempts" bigint NOT NULL DEFAULT 0, "claim" uuid NULL, "claimed_until" timestamptz NULL, "tenant_id" uuid NOT NULL, "alarm_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "push_events_alarms_alarm" FOREIGN KEY ("tenant_id", "alarm_id") REFERENCES "alarms" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "push_events_tenants_tenant" FOREIGN KEY ("tenant_id") REFERENCES "tenants" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "push_event_due" to table: "push_events"
CREATE INDEX "push_event_due" ON "push_events" ("due_at") WHERE pending;
-- Create index "pushevent_alarm_id_stage" to table: "push_events"
CREATE UNIQUE INDEX "pushevent_alarm_id_stage" ON "push_events" ("alarm_id", "stage");
-- Create index "pushevent_tenant_id_id" to table: "push_events"
CREATE UNIQUE INDEX "pushevent_tenant_id_id" ON "push_events" ("tenant_id", "id");
-- Create "push_mutes" table
CREATE TABLE "push_mutes" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "muted_at" timestamptz NOT NULL, "tenant_id" uuid NOT NULL, "user_id" uuid NOT NULL, "device_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "push_mutes_devices_device" FOREIGN KEY ("tenant_id", "device_id") REFERENCES "devices" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "push_mutes_end_users_user" FOREIGN KEY ("tenant_id", "user_id") REFERENCES "end_users" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "push_mutes_tenants_tenant" FOREIGN KEY ("tenant_id") REFERENCES "tenants" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "pushmute_device_id" to table: "push_mutes"
CREATE INDEX "pushmute_device_id" ON "push_mutes" ("device_id");
-- Create index "pushmute_tenant_id_id" to table: "push_mutes"
CREATE UNIQUE INDEX "pushmute_tenant_id_id" ON "push_mutes" ("tenant_id", "id");
-- Create index "pushmute_user_id_device_id" to table: "push_mutes"
CREATE UNIQUE INDEX "pushmute_user_id_device_id" ON "push_mutes" ("user_id", "device_id");
-- Create "push_phones" table
CREATE TABLE "push_phones" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "installation_id" character varying NOT NULL, "platform" character varying NOT NULL, "channel" character varying NOT NULL, "token" character varying NOT NULL, "token_hash" character varying NOT NULL, "locale" character varying NOT NULL, "timezone" character varying NOT NULL, "session_id" uuid NOT NULL, "last_seen_at" timestamptz NOT NULL, "tenant_id" uuid NOT NULL, "user_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "push_phones_end_users_user" FOREIGN KEY ("tenant_id", "user_id") REFERENCES "end_users" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "push_phones_tenants_tenant" FOREIGN KEY ("tenant_id") REFERENCES "tenants" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "pushphone_session_id" to table: "push_phones"
CREATE INDEX "pushphone_session_id" ON "push_phones" ("session_id");
-- Create index "pushphone_tenant_id_channel_token_hash" to table: "push_phones"
CREATE UNIQUE INDEX "pushphone_tenant_id_channel_token_hash" ON "push_phones" ("tenant_id", "channel", "token_hash");
-- Create index "pushphone_tenant_id_id" to table: "push_phones"
CREATE UNIQUE INDEX "pushphone_tenant_id_id" ON "push_phones" ("tenant_id", "id");
-- Create index "pushphone_tenant_id_installation_id" to table: "push_phones"
CREATE UNIQUE INDEX "pushphone_tenant_id_installation_id" ON "push_phones" ("tenant_id", "installation_id");
-- Create index "pushphone_user_id" to table: "push_phones"
CREATE INDEX "pushphone_user_id" ON "push_phones" ("user_id");
-- Create "push_preferences" table
CREATE TABLE "push_preferences" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "enabled" boolean NOT NULL DEFAULT true, "min_severity" character varying NOT NULL DEFAULT 'info', "quiet_enabled" boolean NOT NULL DEFAULT true, "quiet_start" character varying NOT NULL DEFAULT '22:00', "quiet_end" character varying NOT NULL DEFAULT '08:00', "timezone" character varying NOT NULL DEFAULT '', "tenant_id" uuid NOT NULL, "user_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "push_preferences_end_users_user" FOREIGN KEY ("tenant_id", "user_id") REFERENCES "end_users" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "push_preferences_tenants_tenant" FOREIGN KEY ("tenant_id") REFERENCES "tenants" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "pushpreference_tenant_id_id" to table: "push_preferences"
CREATE UNIQUE INDEX "pushpreference_tenant_id_id" ON "push_preferences" ("tenant_id", "id");
-- Create index "pushpreference_user_id" to table: "push_preferences"
CREATE UNIQUE INDEX "pushpreference_user_id" ON "push_preferences" ("user_id");
-- Create "push_queues" table
CREATE TABLE "push_queues" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "updated_at" timestamptz NOT NULL, "due_at" timestamptz NULL, "claim" uuid NULL, "claimed_until" timestamptz NULL, "tenant_id" uuid NOT NULL, "user_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "push_queues_end_users_user" FOREIGN KEY ("tenant_id", "user_id") REFERENCES "end_users" ("tenant_id", "id") ON UPDATE NO ACTION ON DELETE CASCADE, CONSTRAINT "push_queues_tenants_tenant" FOREIGN KEY ("tenant_id") REFERENCES "tenants" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- Create index "pushqueue_due_at" to table: "push_queues"
CREATE INDEX "pushqueue_due_at" ON "push_queues" ("due_at");
-- Create index "pushqueue_tenant_id_id" to table: "push_queues"
CREATE UNIQUE INDEX "pushqueue_tenant_id_id" ON "push_queues" ("tenant_id", "id");
-- Create index "pushqueue_user_id" to table: "push_queues"
CREATE UNIQUE INDEX "pushqueue_user_id" ON "push_queues" ("user_id");
