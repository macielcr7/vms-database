UPDATE dvrs
SET manufacturer = 'dahua'
WHERE LOWER(TRIM(manufacturer)) IN (
  'intelbras',
  'dahua/intelbras',
  'dahua-intelbras'
);
