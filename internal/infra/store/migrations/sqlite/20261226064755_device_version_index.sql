-- Create index "device_tenant_id_product_id_board_type_firmware_version" to table: "devices"
CREATE INDEX `device_tenant_id_product_id_board_type_firmware_version` ON `devices` (`tenant_id`, `product_id`, `board_type`, `firmware_version`);
