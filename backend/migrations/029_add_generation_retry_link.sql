ALTER TABLE generations
    ADD COLUMN retry_of_id BIGINT UNSIGNED NULL,
    ADD INDEX idx_generations_retry_of_id (retry_of_id);
