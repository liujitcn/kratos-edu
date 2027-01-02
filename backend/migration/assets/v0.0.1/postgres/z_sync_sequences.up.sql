-- 固定编号写入后校准自增序列，重放时保留更高的既有序列值。
SELECT setval(pg_get_serial_sequence('base_dict_item', 'id'), GREATEST((SELECT MAX(id) FROM "base_dict_item"), nextval(pg_get_serial_sequence('base_dict_item', 'id'))), true);
SELECT setval(pg_get_serial_sequence('base_job', 'id'), GREATEST((SELECT MAX(id) FROM "base_job"), nextval(pg_get_serial_sequence('base_job', 'id'))), true);
SELECT setval(pg_get_serial_sequence('base_menu', 'id'), GREATEST((SELECT MAX(id) FROM "base_menu"), nextval(pg_get_serial_sequence('base_menu', 'id'))), true);
SELECT setval(pg_get_serial_sequence('base_role', 'id'), GREATEST((SELECT MAX(id) FROM "base_role"), nextval(pg_get_serial_sequence('base_role', 'id'))), true);
