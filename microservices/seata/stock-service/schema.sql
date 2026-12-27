CREATE TABLE inventory (
  id BIGINT PRIMARY KEY,
  available INT NOT NULL
) ENGINE=InnoDB;
INSERT INTO inventory (id, available) VALUES (1, 10);
