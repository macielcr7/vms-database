DELETE FROM role_permissions
WHERE role_id IN (2, 3)
  AND permission_id IN (
    SELECT id
    FROM permissions
    WHERE permission IN ('recording_schedules.read', 'recording_schedules.write')
  );

DELETE FROM permissions
WHERE permission IN ('recording_schedules.read', 'recording_schedules.write');
