ALTER TABLE alerts_log
    MODIFY COLUMN status ENUM('online', 'offline', 'anomaly') NULL;
