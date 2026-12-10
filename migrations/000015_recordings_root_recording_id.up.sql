ALTER TABLE recordings
    ADD COLUMN root_recording_id BIGINT UNSIGNED NULL AFTER replacement_recording_id;

WITH RECURSIVE recording_chain AS (
    SELECT
        root.id,
        root.id AS root_recording_id,
        root.replacement_recording_id
    FROM recordings AS root
    WHERE NOT EXISTS (
        SELECT 1
        FROM recordings AS parent
        WHERE parent.replacement_recording_id = root.id
    )

    UNION ALL

    SELECT
        child.id,
        recording_chain.root_recording_id,
        child.replacement_recording_id
    FROM recordings AS child
    INNER JOIN recording_chain
        ON recording_chain.replacement_recording_id = child.id
)
UPDATE recordings AS target
INNER JOIN recording_chain
    ON recording_chain.id = target.id
SET target.root_recording_id = recording_chain.root_recording_id;

UPDATE recordings
SET root_recording_id = id
WHERE root_recording_id IS NULL;

ALTER TABLE recordings
    MODIFY COLUMN root_recording_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    ADD INDEX idx_recordings_root_recording_id (root_recording_id);
